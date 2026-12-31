// Command fixture-gate is an optional integration fixture, not a proxy.
// It has no real provider, secrets, caller-supplied endpoint, tool execution
// or model transport other than a fixed in-process synthetic SSE responder.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	modelID = "probe"
	prompt = "Return only OK."
	dummyAuth = "Bearer fixture-no-real-key"
	requestPath = "/v1/chat/completions"
	maxConfig = 8192
)

type Contract struct {
	Schema int `json:"schema"`
	Model string `json:"model"`
	PromptSHA string `json:"prompt_sha256"`
	Arrivals int `json:"max_arrivals"`
	Forwards int `json:"max_forwards"`
	MaxBodyBytes int64 `json:"max_body_bytes"`
	MaxTotalBytes int64 `json:"max_total_body_bytes"`
	WallMS int `json:"wall_ms"`
	First429 bool `json:"first_429"`
}

func digest(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func (c Contract) validate() error {
	decoded, err := hex.DecodeString(c.PromptSHA)
	if c.Schema != 1 || c.Model == "" || len(c.Model)>32 || !validModel(c.Model) ||
		err != nil || len(decoded)!=32 || c.PromptSHA != strings.ToLower(c.PromptSHA) ||
		c.Arrivals<1 || c.Arrivals>128 || c.Forwards<0 || c.Forwards>c.Arrivals ||
		c.MaxBodyBytes<64 || c.MaxBodyBytes>128<<10 || c.MaxTotalBytes<c.MaxBodyBytes ||
		c.MaxTotalBytes>16<<20 || c.WallMS<10 || c.WallMS>60000 {
		return errors.New("invalid synthetic admission contract")
	}
	return nil
}

func validModel(s string) bool {
	for _, r:=range s {
		if (r<'a'||r>'z')&&(r<'0'||r>'9')&&r!='-' {return false}
	}
	return true
}

// Reject duplicate members and nested unbounded depth before ordinary JSON
// decode. json.Unmarshal alone accepts last-wins duplicate keys.
func uniqueJSON(raw []byte) error {
	d:=json.NewDecoder(bytes.NewReader(raw))
	var walk func(int) error
	walk=func(depth int)error{
		if depth>24{return errors.New("JSON nesting too deep")}
		t,e:=d.Token();if e!=nil{return e}
		switch t{
		case json.Delim('{'):
			seen:=map[string]bool{}
			for d.More(){
				k,e:=d.Token();if e!=nil{return e}
				s,ok:=k.(string);if !ok||seen[s]{return errors.New("duplicate or invalid object key")};seen[s]=true
				if e=walk(depth+1);e!=nil{return e}
			}
			t,e=d.Token();if e!=nil||t!=json.Delim('}'){return errors.New("invalid object")}
		case json.Delim('['):
			for d.More(){if e=walk(depth+1);e!=nil{return e}}
			t,e=d.Token();if e!=nil||t!=json.Delim(']'){return errors.New("invalid array")}
		}
		return nil
	}
	if err:=walk(0);err!=nil{return err}
	if _,e:=d.Token();!errors.Is(e,io.EOF){return errors.New("trailing JSON")}
	return nil
}

func loadContract(raw []byte, expected string) (Contract,error) {
	var c Contract
	if len(raw)>maxConfig||digest(raw)!=expected{return c,errors.New("contract size or SHA-256 mismatch")}
	if e:=uniqueJSON(raw);e!=nil{return c,e}
	var obj map[string]json.RawMessage
	if e:=json.Unmarshal(raw,&obj);e!=nil{return c,e}
	for _,k:=range []string{"schema","model","prompt_sha256","max_arrivals","max_forwards","max_body_bytes","max_total_body_bytes","wall_ms","first_429"} {
		v,ok:=obj[k];if !ok||bytes.Equal(bytes.TrimSpace(v),[]byte("null")){return c,errors.New("exact non-null contract required")}
	}
	if len(obj)!=9{return c,errors.New("unknown contract fields")}
	if e:=json.Unmarshal(raw,&c);e!=nil{return c,e}
	return c,c.validate()
}

type Counters struct {
	Arrived int `json:"arrived"`
	Reserved int `json:"forward_reserved"`
	Synthetic int `json:"synthetic_invocations"`
	Rejected int `json:"rejected"`
	BodyReserved int64 `json:"body_bytes_reserved"`
	BodyRead int64 `json:"body_bytes_read"`
	Statuses []int `json:"synthetic_statuses"`
	Reasons map[string]int `json:"rejection_reasons"`
}

type Gate struct{
	mu sync.Mutex
	c Contract
	deadline time.Time
	n Counters
	now func()time.Time
}
func newGate(c Contract, clock func()time.Time)*Gate{
	return &Gate{c:c,deadline:clock().Add(time.Duration(c.WallMS)*time.Millisecond),now:clock,n:Counters{Statuses:[]int{},Reasons:map[string]int{}}}
}
func(g *Gate)rejectLocked(reason string){g.n.Rejected++;g.n.Reasons[reason]++}
func(g *Gate)snapshot()Counters{
	g.mu.Lock();defer g.mu.Unlock()
	n:=g.n;n.Statuses=append([]int{},n.Statuses...);n.Reasons=map[string]int{}
	for k,v:=range g.n.Reasons{n.Reasons[k]=v}
	return n
}
func(g *Gate)arrival()(bool,string){
	g.mu.Lock();defer g.mu.Unlock()
	g.n.Arrived++
	if g.n.Arrived>g.c.Arrivals{g.rejectLocked("arrival-cap");return false,"arrival-cap"}
	if !g.now().Before(g.deadline){g.rejectLocked("deadline");return false,"deadline"}
	return true,""
}
func(g *Gate)reserveBytes(n int64)(bool,string){
	g.mu.Lock();defer g.mu.Unlock()
	if !g.now().Before(g.deadline){g.rejectLocked("deadline");return false,"deadline"}
	// Require an explicit length, never read chunked/ambiguous bodies. Count
	// reservation even when a body is malformed or disconnected afterward.
	if n<=0||n>g.c.MaxBodyBytes||n>g.c.MaxTotalBytes-g.n.BodyReserved{
		g.rejectLocked("byte-cap-or-length");return false,"byte-cap-or-length"
	}
	g.n.BodyReserved+=n
	return true,""
}
func(g *Gate)reserveForward()(int,string){
	g.mu.Lock();defer g.mu.Unlock()
	if !g.now().Before(g.deadline){g.rejectLocked("deadline");return 0,"deadline"}
	if g.n.Reserved>=g.c.Forwards{g.rejectLocked("forward-cap");return 0,"forward-cap"}
	// A started fixture invocation is charged once before any response.
	// No refund for 429, malformed response, interruption or retry.
	g.n.Reserved++
	status:=200
	if g.c.First429&&g.n.Reserved==1{status=429}
	return status,""
}
func deny(w http.ResponseWriter,status int,reason string){
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error":map[string]string{"message":"Fixture gate refused: "+reason,"type":"fixture_admission_denied","code":"fixture_denied"}})
}
func(g *Gate)reject(w http.ResponseWriter,reason string){
	g.mu.Lock();g.rejectLocked(reason);g.mu.Unlock()
	deny(w,http.StatusForbidden,reason)
}

func textContent(raw json.RawMessage)(string,error){
	var str string
	if e:=json.Unmarshal(raw,&str);e==nil&&!bytes.Equal(raw,[]byte("null")){return str,nil}
	var parts []map[string]json.RawMessage
	if e:=json.Unmarshal(raw,&parts);e!=nil||len(parts)==0||len(parts)>16{return "",errors.New("invalid content")}
	var builder strings.Builder
	for _,p:=range parts {
		var t,s string
		if len(p)!=2||json.Unmarshal(p["type"],&t)!=nil||t!="text"||json.Unmarshal(p["text"],&s)!=nil||bytes.Equal(p["text"],[]byte("null")){
			return "",errors.New("non-text content")
		}
		builder.WriteString(s)
	}
	return builder.String(),nil
}
func validateRequest(raw []byte,c Contract)error{
	if e:=uniqueJSON(raw);e!=nil{return e}
	var o map[string]json.RawMessage
	if e:=json.Unmarshal(raw,&o);e!=nil{return e}
	var model string
	var stream bool
	if json.Unmarshal(o["model"],&model)!=nil||model!=c.Model||model!=modelID||
		json.Unmarshal(o["stream"],&stream)!=nil||!stream {
		return errors.New("wrong model or streaming shape")
	}
	// Tolerate only known harmless SDK rendering fields, never opaque tool,
	// functions, alternate routes, audio or unknown provider features.
	allowed:=map[string]bool{"model":true,"messages":true,"stream":true,"stream_options":true,
		"temperature":true,"max_tokens":true,"max_completion_tokens":true,"top_p":true,"user":true,
		"store":true,"reasoning_effort":true,"tools":true,"tool_choice":true,"parallel_tool_calls":true,"include_usage":true}
	for k:=range o{if !allowed[k]{return errors.New("unsupported request field")}}
	if v,ok:=o["tools"];ok&&!bytes.Equal(v,[]byte("null"))&&!bytes.Equal(v,[]byte("[]")){return errors.New("tools disabled")}
	if v,ok:=o["tool_choice"];ok&&!bytes.Equal(v,[]byte("null"))&&!bytes.Equal(v,[]byte("\"none\"")){return errors.New("tool choice disabled")}
	var messages []map[string]json.RawMessage
	if json.Unmarshal(o["messages"],&messages)!=nil||len(messages)<1||len(messages)>4{return errors.New("unexpected message count")}
	for i,m:=range messages{
		if len(m)!=2{return errors.New("unexpected message shape")}
		var role string
		if json.Unmarshal(m["role"],&role)!=nil{return errors.New("invalid message role")}
		last:=i==len(messages)-1
		if last&&role!="user"||!last&&role!="system"&&role!="developer"{return errors.New("unexpected message role")}
		content,e:=textContent(m["content"]);if e!=nil{return e}
		if last&&(digest([]byte(content))!=c.PromptSHA||content!=prompt){return errors.New("wrong sealed prompt")}
	}
	return nil
}
func(g *Gate)ServeHTTP(w http.ResponseWriter,r *http.Request){
	ok,reason:=g.arrival()
	if !ok{deny(w,http.StatusForbidden,reason);return}
	host,_,e:=net.SplitHostPort(r.RemoteAddr)
	if e!=nil||net.ParseIP(host)==nil||!net.ParseIP(host).IsLoopback()||r.Method!="POST"||
		r.URL.Path!=requestPath||r.URL.RawPath!=""||r.URL.RawQuery!=""||r.URL.IsAbs()||
		len(r.TransferEncoding)!=0||r.Header.Get("Authorization")!=dummyAuth||
		!strings.HasPrefix(r.Header.Get("Content-Type"),"application/json"){
		g.reject(w,"protocol");return
	}
	ok,reason=g.reserveBytes(r.ContentLength)
	if !ok{deny(w,http.StatusForbidden,reason);return}
	// Read time is bound by the HTTP server's ReadTimeout and slot deadline.
	// A per-connection read deadline shortens it to the latter.
	readDeadline := g.now().Add(3*time.Second)
	if g.deadline.Before(readDeadline) { readDeadline = g.deadline }
	// The server listener wrapper below ensures subsequent SetReadDeadline
	// calls may shorten but never extend the connection's initial bound.
	_ = http.NewResponseController(w).SetReadDeadline(readDeadline)
	body,err:=io.ReadAll(io.LimitReader(r.Body,r.ContentLength))
	g.mu.Lock();g.n.BodyRead+=int64(len(body));g.mu.Unlock()
	if err!=nil||int64(len(body))!=r.ContentLength{g.reject(w,"body-read");return}
	if e:=validateRequest(body,g.c);e!=nil{g.reject(w,"sealed-payload");return}
	status,why:=g.reserveForward()
	if status==0{deny(w,http.StatusForbidden,why);return}
	g.synthetic(w,status)
}

func(g *Gate) synthetic(w http.ResponseWriter,status int){
	g.mu.Lock()
	g.n.Synthetic++
	g.n.Statuses=append(g.n.Statuses,status)
	g.mu.Unlock()
	// No other HTTP client exists in this program. "Forwarded" means reaching
	// THIS fixed mock responder; never reveal/forward caller payload.
	if status==429{
		w.Header().Set("content-type","application/json");w.Header().Set("retry-after","0")
		w.WriteHeader(status);_,_=io.WriteString(w,`{"error":{"message":"Fixture retry once","type":"rate_limit_error","code":"rate_limit_exceeded"}}`);return
	}
	w.Header().Set("Content-Type","text/event-stream")
	w.Header().Set("Cache-Control","no-cache")
	w.Header().Set("Connection","close")
	for _,s:=range []string{
		`{"id":"fixture","object":"chat.completion.chunk","created":0,"model":"probe","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}`,
		`{"id":"fixture","object":"chat.completion.chunk","created":0,"model":"probe","choices":[{"index":0,"delta":{"content":"OK"},"finish_reason":null}]}`,
		`{"id":"fixture","object":"chat.completion.chunk","created":0,"model":"probe","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
		`{"id":"fixture","object":"chat.completion.chunk","created":0,"model":"probe","choices":[],"usage":{"prompt_tokens":5,"completion_tokens":1,"total_tokens":6}}`,
	}{_,_=fmt.Fprintf(w,"data: %s\n\n",s)}
	_,_=io.WriteString(w,"data: [DONE]\n\n")
}

// boundedConn clamps all net/http deadline updates to the connection's
// absolute read window; it also prevents a handler from extending a prior
// read deadline by requesting a later timestamp.
type boundedConn struct {
	net.Conn
	mu sync.Mutex
	readEnd time.Time
}
func(c *boundedConn)SetReadDeadline(t time.Time)error{
	c.mu.Lock();defer c.mu.Unlock()
	if !t.IsZero()&&t.Before(c.readEnd){c.readEnd=t}
	return c.Conn.SetReadDeadline(c.readEnd)
}
func(c *boundedConn)SetDeadline(t time.Time)error{
	if e:=c.SetReadDeadline(t);e!=nil{return e}
	return c.Conn.SetWriteDeadline(t)
}
type boundedListener struct{net.Listener; slotEnd time.Time}
func(l boundedListener)Accept()(net.Conn,error){
	c,e:=l.Listener.Accept();if e!=nil{return nil,e}
	end:=time.Now().Add(3*time.Second);if l.slotEnd.Before(end){end=l.slotEnd}
	if e=c.SetReadDeadline(end);e!=nil{_ = c.Close();return nil,e}
	return &boundedConn{Conn:c,readEnd:end},nil
}
func main(){
	contract:=flag.String("contract","","private synthetic contract JSON")
	pin:=flag.String("sha256","","expected exact contract byte digest")
	flag.Parse()
	if flag.NArg()!=0||*contract==""{fmt.Fprintln(os.Stderr,"usage: fixture-gate -contract FILE -sha256 SHA");os.Exit(2)}
	ls,e:=os.Lstat(*contract);if e!=nil||!ls.Mode().IsRegular(){fmt.Fprintln(os.Stderr,"expected regular fixture contract");os.Exit(2)}
	f,e:=os.Open(*contract);if e!=nil{fmt.Fprintln(os.Stderr,"cannot open fixture contract");os.Exit(2)}
	st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||!os.SameFile(ls,st)||st.Size()>maxConfig{f.Close();fmt.Fprintln(os.Stderr,"expected bounded regular contract");os.Exit(2)}
	raw,e:=io.ReadAll(io.LimitReader(f,maxConfig+1));f.Close();if e!=nil{fmt.Fprintln(os.Stderr,"cannot read fixture contract");os.Exit(2)}
	c,e:=loadContract(raw,*pin);if e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(2)}
	ln,e:=net.Listen("tcp4","127.0.0.1:0");if e!=nil{fmt.Fprintln(os.Stderr,"listen failed");os.Exit(2)}
	g:=newGate(c,time.Now)
	srv:=&http.Server{Handler:g,ReadHeaderTimeout:2*time.Second,ReadTimeout:3*time.Second,WriteTimeout:3*time.Second,IdleTimeout:time.Second,MaxHeaderBytes:8192}
	enc:=json.NewEncoder(os.Stdout)
	_ = enc.Encode(map[string]any{"scope":"synthetic-loopback-no-upstream","url":"http://"+ln.Addr().String()+"/v1","contract_sha256":*pin})
	done:=make(chan struct{})
	go func(){defer close(done);_ = srv.Serve(boundedListener{ln,g.deadline})}()
	// Operator sends one byte on stdin to finish; a fixed deadline also
	// terminates idle process. Never expose an HTTP stats/shutdown endpoint.
	stop:=make(chan struct{},1)
	go func(){var b [1]byte;_,_=os.Stdin.Read(b[:]);stop<-struct{}{}}()
	timer:=time.NewTimer(time.Until(g.deadline));defer timer.Stop()
	select{case <-stop:case <-timer.C:case <-done:}
	ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel()
	if e=srv.Shutdown(ctx);e!=nil{_ = srv.Close();fmt.Fprintln(os.Stderr,"gate shutdown incomplete");os.Exit(2)}
	<-done
	_ = enc.Encode(map[string]any{"scope":"synthetic-loopback-no-upstream","contract_sha256":*pin,"counters":g.snapshot(),"real_inference_calls":0,"token_cost":"synthetic-unmeasured"})
}
