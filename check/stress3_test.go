package check

import (
	"strings"
	"testing"
)

// DEV-2220, a sketch that fails today, F-C: a gate that calls a
// function kept in a property of its environment hands it the gate's
// transaction, and nothing the function does is held against the
// gate: read (expr.go) records a top-level val or a fun, and a
// property is neither. An interface's fun in the same place is
// followed to every override (TestGateWrites).
func TestStress3GateCallsAFunctionOfItsEnvironment(t *testing.T) {
	head := strings.Replace(rpc(), "data class Env(val n: Int)", "data class Env(val n: Int, val hook: (Tx) -> Int)", 1) +
		"data class P(val n: Int)\nfun v(env: Env, p: P, input: Unit): Either<String, Unit> = either { }\n"
	for _, gate := range []string{
		"fun g(tx: Tx, env: Env, request: Request): Either<String, P> = either { P(env.hook(tx)) }",
		"fun run(tx: Tx, f: (Tx) -> Int): Int = f(tx)\nfun g(tx: Tx, env: Env, request: Request): Either<String, P> = either { P(run(tx, env.hook)) }",
	} {
		_, errs := run(t, head+gate+"\napi ops unchecked { v gatedBy g }")
		if len(errs) != 1 || errs[0].Code != "gate-writes" {
			t.Errorf("%s\n got %v\nwant one gate-writes", gate, errs)
		}
	}
}
