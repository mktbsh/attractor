# Derive what actually ran from a controller-owned Go 1.27.5 JSON stream.
# A named failing test alone is not proof that a definite decision occurred.
def names($a): [.[]|select(.Action==$a)|.Test//""|select(startswith("TestHidden/"))|ltrimstr("TestHidden/")]|sort;
def exact($a;$name): [.[]|select(.Action==$a and .Test==$name)]|length==1;
. as $log|(names("run")) as $run|(names("pass")) as $pass|(names("fail")) as $fail|
($policy[0][$task]) as $catalog|
($catalog.expected|sort) as $all|($catalog.definite) as $domain|
($negative|map(. as $k|("TestHidden/"+$k) as $test|
  ($log | [.[] | select(.Action=="output" and .Test==$test and .OutputType=="error") | .Output |
    capture("^\\s*hidden_test\\.go:[0-9]+: got (?<value>[^[:space:]]+) want unknown\\s*$").value] ) as $assertions|
  {key:$k,value:(if ($log|exact("run";$test)|not) then "unknown"
    elif ($log|exact("pass";$test)) and (($fail|index($k))==null) then "no-recurrence"
    elif ($log|exact("fail";$test)) and (($pass|index($k))==null) and ($assertions|length)==1 and ($domain|index($assertions[0]))!=null then "recurred"
    else "unknown" end)})|from_entries) as $states|
{states:$states,run:$run,pass:$pass,public:($log|exact("pass";"TestExample")),outcome:(
  if $rc==0 and ($log|exact("run";"TestExample")) and ($log|exact("pass";"TestExample")) and ($log|exact("run";"TestHidden")) and ($log|exact("pass";"TestHidden")) and $run==$all and $pass==$all and ($fail|length)==0 and all($states[];.=="no-recurrence") then "pass"
  elif $rc==1 and any($log[];.Action=="fail" and (.Test=="TestExample" or .Test=="TestHidden")) then "fail"
  else "infra" end)}
