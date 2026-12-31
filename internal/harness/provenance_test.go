package harness

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func followup(t *testing.T) (Git, Plan, Bindings, string) {
	t.Helper()
	g, p, ids := fixture(t)
	slot := p.Slots[2]
	after := ids["configure"]
	delete(ids, "configure")
	p.Slots = p.Slots[:2]
	ctx := context.Background()
	r, e := Run(ctx, g, p, ids)
	must(t, e)
	dir := t.TempDir()
	first, e := Save(dir, r)
	must(t, e)
	b, e := Encode(slot)
	must(t, e)
	spec := filepath.Join(dir, "slot.json")
	put(t, spec, string(b))
	file, e := Extend(ctx, g, first, spec, dir)
	must(t, e)
	next, e := OpenPlan(file)
	must(t, e)
	ids["configure"] = after
	return g, next, ids, dir
}
func TestPriorForgeryRejectedBeforeExecution(t *testing.T) {
	g, p, ids, dir := followup(t)
	ctx := context.Background()
	p.Prior.Receipt = strings.Repeat("a", 64)
	if _, e := Run(ctx, g, p, ids); e == nil {
		t.Fatal("nonexistent prior accepted")
	}
	adapter := filepath.Join(dir, "agent")
	must(t, os.WriteFile(adapter, []byte("#!/bin/sh\nexit 99\n"), 0700))
	out := filepath.Join(dir, "untouched")
	if _, e := Dispatch(ctx, g, p, "configure", adapter, out, ids["cache"]); e == nil {
		t.Fatal("forged dispatch accepted")
	}
	if _, e := os.Stat(out); !os.IsNotExist(e) {
		t.Fatal("forged dispatch should fail before creating checkout")
	}
}
func TestPriorContractAndReplayForgeryRejected(t *testing.T) {
	g, p, ids, dir := followup(t)
	ctx := context.Background()
	r, e := Run(ctx, g, p, ids)
	must(t, e)
	p.Task = "A different contract"
	if _, e = Run(ctx, g, p, ids); e == nil {
		t.Fatal("unrelated prior accepted")
	}
	r.Plan = p
	b, e := Encode(r)
	must(t, e)
	f := filepath.Join(dir, digest(b)+".json")
	put(t, f, string(b))
	if _, e = Verify(ctx, g, f); e == nil {
		t.Fatal("forged receipt accepted")
	}
}
func TestChainVerifiesWithoutPriorFiles(t *testing.T) {
	g, p, ids, dir := followup(t)
	ctx := context.Background()
	r, e := Run(ctx, g, p, ids)
	must(t, e)
	receipt, e := Save(dir, r)
	must(t, e)
	git(t, g.Repo, "checkout", "--detach", ids["retry"])
	put(t, filepath.Join(g.Repo, "app.json"), "{\"port\":443}")
	git(t, g.Repo, "commit", "-qam", "retry treatment")
	slot := Slot{"retry-treatment", "Change retry port", &Intervention{"retry", "app.json", "Port mismatch persists under retry approach"}}
	b, e := Encode(slot)
	must(t, e)
	sp := filepath.Join(dir, "next.json")
	put(t, sp, string(b))
	file, e := Extend(ctx, g, receipt, sp, dir)
	must(t, e)
	next, e := OpenPlan(file)
	must(t, e)
	ids["retry-treatment"] = git(t, g.Repo, "rev-parse", "HEAD")
	final, e := Run(ctx, g, next, ids)
	must(t, e)
	if len(final.Comparisons) != 2 || final.Comparisons[1].Outcome != "recovered" {
		t.Fatal(final.Comparisons)
	}
	f, e := Save(dir, final)
	must(t, e)
	must(t, os.Remove(filepath.Join(dir, p.Prior.Receipt+".json")))
	must(t, os.Remove(receipt))
	_, e = Verify(ctx, g, f)
	must(t, e)
	next.Prior.Previous.Receipt = strings.Repeat("b", 64)
	if _, e = Run(ctx, g, next, ids); e == nil {
		t.Fatal("forged grandparent accepted")
	}
}
func TestFollowupDispatchRejectsFixedSlotAndWrongControl(t *testing.T) {
	g, p, ids, dir := followup(t)
	ctx := context.Background()
	adapter := filepath.Join(dir, "agent")
	must(t, os.WriteFile(adapter, []byte("#!/bin/sh\nexit 99\n"), 0700))
	out := filepath.Join(dir, "untouched")
	for _, tc := range []struct{ id, ctrl string }{{"cache", ""}, {"configure", ids["retry"]}} {
		if _, e := Dispatch(ctx, g, p, tc.id, adapter, out, tc.ctrl); e == nil {
			t.Fatal("invalid dispatch accepted")
		}
		if _, e := os.Stat(out); !os.IsNotExist(e) {
			t.Fatal("dispatch validation occurred after creating checkout")
		}
	}
}
