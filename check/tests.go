package check

import (
	"slices"

	"github.com/Cloud-Limo/kogo/syntax"
)

// Tests (spec/16-tests.md 16.1): each a declaration of a test file,
// its block taking the file's environment.

// tests reads each file's environment and its tests, and queues the
// check of each test's block with the bodies.
func (c *checker) tests(program []*syntax.File) {
	for _, f := range program {
		if f.Env == nil && f.Tests == nil {
			continue
		}
		c.enter(f, c.pkgOf(f.Package.Name))
		var first syntax.Node = f.Env
		if f.Env == nil {
			first = f.Tests[0]
		}
		switch {
		case !f.IsTest():
			c.errorf(first, "test-file", "%s holds a test or an environment, which stand in a file named _test.kg alone, one that kogo emit leaves out and kogo test runs: move them into one (spec/16-tests.md 16.1)", f.Name)
			continue
		case f.Env == nil:
			c.errorf(first, "environment", "this file holds tests and does not say what their env is: write environment Env after the imports, with the type every test's env takes, or environment Unit for none (spec/16-tests.md 16.1)")
			continue
		case f.Tests == nil:
			c.errorf(f.Env, "environment", "this file holds no test, and environment says what a test's env is: remove the line, or add a test (spec/16-tests.md 16.1)")
		}
		env := c.typ(f.Env.Type)
		c.info.Envs[f] = env
		c.keptEnv(f.Env, env)
		// A Db the environment holds is the test main's database, and a
		// committing test's own is a copy: code handed the first writes
		// where the test does not read.
		// Read once the properties have their types.
		if i := slices.IndexFunc(f.Tests, func(t *syntax.Test) bool { return t.Committing }); i >= 0 {
			c.later(&c.bodies, func() {
				if path := c.reachesDb(env, map[*TypeDecl]bool{}); path != "" {
					c.errorf(f.Env, "env-db", "this file's environment holds a Db, at %s, and the file holds a committing test, on line %d: that Db is the test main's database and not the test's copy, so code handed it writes where the test does not read; take the Db out of the environment and hand the code the test's own db (spec/16-tests.md 16.2)", path, f.Tests[i].Line)
				}
			})
		}
		said := map[string]*syntax.Test{}
		for _, t := range f.Tests {
			if u := said[t.Text()]; u != nil {
				c.errorf(t.Sentence, "duplicate-test", "the test on line %d says this too, and a sentence is how a person finds a test: make each say what its own test shows, led by what it tests (spec/16-tests.md 16.1)", u.Line)
			}
			said[t.Text()] = t
			// A test's block takes the test's transaction, or a Db for a
			// committing test, and the environment.
			handle := c.prelude("SerializableTx")
			if t.Committing {
				handle = c.prelude("Db")
			}
			c.later(&c.bodies, func() {
				c.inTest = t
				defer func() { c.inTest = nil }()
				c.lambda(t.Body, []Type{&Named{Decl: handle}, env}, tUnit)
			})
		}
	}
}
