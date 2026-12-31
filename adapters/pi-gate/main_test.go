package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)
func testContract()Contract{
	return Contract{1,modelID,digest([]byte(prompt)),32,4,4096,128*1024,10000,false}
}
func request(body string)*http.Request{
	r:=httptest.NewRequest("POST",requestPath,bytes.NewBufferString(body))
	r.RemoteAddr="127.0.0.1:47811"
	r.Header.Set("Authorization",dummyAuth);r.Header.Set("Content-Type","application/json")
	return r
}
const good = `{"model":"probe","stream":true,"messages":[{"role":"user","content":"Return only OK."}]}`
func call(g *Gate,r *http.Request)int{
	w:=httptest.NewRecorder();g.ServeHTTP(w,r);return w.Code
}

func TestAtomicReservations(t *testing.T){
	c:=testContract()
	c.Arrivals=16;c.Forwards=3
	g:=newGate(c,time.Now)
	var wg sync.WaitGroup
	for i:=0;i<32;i++{wg.Add(1);go func(){defer wg.Done();call(g,request(good))}()}
	wg.Wait()
	n:=g.snapshot()
	if n.Arrived!=32||n.Reserved!=3||n.Synthetic!=3||n.Rejected!=29||n.Reasons["arrival-cap"]!=16||n.Reasons["forward-cap"]!=13||n.BodyReserved!=16*int64(len(good))||n.BodyRead!=n.BodyReserved{
		t.Fatal(n)
	}
}
func TestMalformedProtocolBytesAndDeadline(t *testing.T){
	now:=time.Now()
	clock:=func()time.Time{return now}
	c:=testContract();c.Forwards=1;c.MaxBodyBytes=512;c.MaxTotalBytes=1024
	g:=newGate(c,clock)
	for _,bad:=range []string{
		`{"model":"probe","model":"probe","stream":true,"messages":[]}`,
		`{"model":"probe","stream":true,"messages":[{"role":"user","content":"wrong"}]}`,
		`{"model":"probe","stream":true,"messages":[{"role":"user","content":[{"type":"image","url":"http://example.invalid"}]}]}`,
	}{
		if call(g,request(bad))!=403{t.Fatal("accepted malformed")}
	}
	r:=request(good);r.RemoteAddr="192.0.2.1:1000"
	if call(g,r)!=403{t.Fatal("accepted remote")}
	r=request(good);r.ContentLength=999
	if call(g,r)!=403{t.Fatal("accepted oversize")}
	r=request(good);r.ContentLength=-1
	if call(g,r)!=403{t.Fatal("accepted unknown length")}
	if g.snapshot().Synthetic!=0{t.Fatal("invalid request reached responder")}
	now=now.Add(11*time.Second)
	if call(g,request(good))!=403{t.Fatal("accepted after deadline")}
	if g.snapshot().Synthetic!=0||g.snapshot().Reasons["deadline"]!=1{t.Fatal(g.snapshot())}
}
func TestBudgetAndRetryNoRefund(t *testing.T){
	c:=testContract();c.Forwards=1;c.First429=true;g:=newGate(c,time.Now)
	if call(g,request(good))!=429||call(g,request(good))!=403{t.Fatal("retry should not enter responder")}
	if n:=g.snapshot();n.Arrived!=2||n.Synthetic!=1||n.Reserved!=1||n.Rejected!=1||len(n.Statuses)!=1||n.Statuses[0]!=429{t.Fatal(n)}
	c.Forwards=2;g=newGate(c,time.Now)
	if call(g,request(good))!=429||call(g,request(good))!=200{t.Fatal("allowed retry not observed")}
	if n:=g.snapshot();n.Synthetic!=2||n.Rejected!=0{t.Fatal(n)}
}
func TestAggregateByteReservationAndPartialBody(t *testing.T){
	c:=testContract();c.MaxBodyBytes=128;c.MaxTotalBytes=128
	g:=newGate(c,time.Now)
	r:=request(good);r.ContentLength=int64(len(good)+1)
	if call(g,r)!=403{t.Fatal("partial body accepted")}
	if call(g,request(good))!=403{t.Fatal("partial reservation was refunded")}
	n:=g.snapshot()
	if n.Reserved!=0||n.Reasons["body-read"]!=1||n.Reasons["byte-cap-or-length"]!=1||
	   n.BodyReserved!=int64(len(good)+1)||n.BodyRead!=int64(len(good)){t.Fatal(n)}
}
func TestExactContract(t *testing.T){
	c:=testContract();raw,_:=json.Marshal(c)
	if _,e:=loadContract(raw,digest(raw));e!=nil{t.Fatal(e)}
	if _,e:=loadContract(raw,digest([]byte("wrong")));e==nil{t.Fatal("bad digest accepted")}
	for _,bad:=range [][]byte{
		append([]byte(`{"schema":1,`),raw[1:]...),
		bytes.Replace(raw,[]byte(`"first_429":false`),[]byte(`"first_429":null`),1),
		bytes.Replace(raw,[]byte(`"first_429":false`),[]byte(`"extra":false`),1),
		bytes.Replace(raw,[]byte(`"max_arrivals":32`),[]byte(`"max_arrivals":0`),1),
	}{
		if _,e:=loadContract(bad,digest(bad));e==nil{t.Fatal("invalid contract accepted",string(bad))}
	}
}

func TestActualSlowBodyDeadline(t *testing.T){
	c:=testContract()
	c.WallMS=180
	g:=newGate(c,time.Now)
	s:=httptest.NewUnstartedServer(g)
	s.Config.ReadHeaderTimeout=time.Second
	s.Config.ReadTimeout=3*time.Second
	s.Config.WriteTimeout=3*time.Second
	s.Listener=boundedListener{s.Listener,g.deadline}
	s.Start()
	defer s.Close()
	conn,e:=net.DialTimeout("tcp",s.Listener.Addr().String(),time.Second);if e!=nil{t.Fatal(e)}
	defer conn.Close()
	_ =conn.SetDeadline(time.Now().Add(2*time.Second))
	head:="POST "+requestPath+" HTTP/1.1\r\nHost: 127.0.0.1\r\nAuthorization: "+dummyAuth+"\r\nContent-Type: application/json\r\nConnection: close\r\nContent-Length: 100\r\n\r\n{"
	if _,e=io.WriteString(conn,head);e!=nil{t.Fatal(e)}
	start:=time.Now()
	response,e:=io.ReadAll(conn);if e!=nil{t.Fatal(e)}
	if time.Since(start)>time.Second{t.Fatal("slot deadline not enforced")}
	if !strings.Contains(string(response),"403 Forbidden"){t.Fatalf("expected actual rejection: %q",response)}
	n:=g.snapshot()
	if n.Arrived!=1||n.Reserved!=0||n.Synthetic!=0||n.Rejected!=1||
		n.BodyReserved!=100||n.BodyRead!=1||n.Reasons["body-read"]!=1{t.Fatal(n)}
}

func TestConnectionDeadlineNeverExtended(t *testing.T){
	local,remote:=net.Pipe();defer local.Close();defer remote.Close()
	initial:=time.Now().Add(time.Second)
	c:=&boundedConn{Conn:local,readEnd:initial}
	if e:=c.SetReadDeadline(initial.Add(time.Hour));e!=nil{t.Fatal(e)}
	if !c.readEnd.Equal(initial){t.Fatal("extended initial bound")}
	shorter:=initial.Add(-time.Millisecond)
	if e:=c.SetDeadline(shorter);e!=nil{t.Fatal(e)}
	if e:=c.SetReadDeadline(time.Time{});e!=nil{t.Fatal(e)}
	if !c.readEnd.Equal(shorter){t.Fatal("server cleared earlier read bound")}
}
