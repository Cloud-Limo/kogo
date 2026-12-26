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
// followed to every override (TestGateWrites). One that takes no
// transaction can hold a Db and write through another connection,
// which the server's read-only hold of a SerializableTx gate does not
// see either; and the function may sit in a List, a nullable or a
// generic class.
func TestStress3GateCallsAFunctionOfItsEnvironment(t *testing.T) {
	for _, c := range [][2]string{
		{"val hook: (Tx) -> Int", "fun g(tx: Tx, env: Env, request: Request): Either<String, P> = either { P(env.hook(tx)) }"},
		{"val hook: (Tx) -> Int", "fun run(tx: Tx, f: (Tx) -> Int): Int = f(tx)\nfun g(tx: Tx, env: Env, request: Request): Either<String, P> = either { P(run(tx, env.hook)) }"},
		{"val hook: () -> Int", "fun g(tx: SerializableTx, env: Env, request: Request): Either<String, P> = either { P(env.hook()) }"},
		{"val hooks: List<(Tx) -> Int>", "fun g(tx: Tx, env: Env, request: Request): Either<String, P> = either { P(env.hooks.map { h -> h(tx) }.size) }"},
		{"val hook: (() -> Int)?", "fun g(tx: SerializableTx, env: Env, request: Request): Either<String, P> = either {\n    val h = env.hook\n    P(if (h != null) h() else 0)\n}"},
		{"val box: Box<() -> Int>", "data class Box<T>(val held: T)\nfun g(tx: SerializableTx, env: Env, request: Request): Either<String, P> = either { P(env.box.held()) }"},
	} {
		head := strings.Replace(rpc(), "data class Env(val n: Int)", "data class Env(val n: Int, "+c[0]+")", 1) +
			"data class P(val n: Int)\nfun v(env: Env, p: P, input: Unit): Either<String, Unit> = either { }\n"
		_, errs := run(t, head+c[1]+"\napi ops unchecked { v gatedBy g }")
		if len(errs) != 1 || errs[0].Code != "gate-writes" {
			t.Errorf("%s\n got %v\nwant one gate-writes", c[1], errs)
		}
	}
}
