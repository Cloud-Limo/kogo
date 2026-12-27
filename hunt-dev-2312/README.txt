DEV-2312's probes and sketches, kept as they ran: text files, so that no
task reads them. The Answer and its report say what each showed.

dump.go.txt, dump_this.go.txt, dump-main.patch.py.txt
    check.Dump: for every node of a program, what it refers to, what it
    calls, its type and whether it is narrowed. dump.go goes in check/ of
    both checkers, dump_this.go in the PR's alone, and the .py adds the
    call to cmd/kogo/main.go; KOGO_DUMP=<file> kogo check <dir> writes it.
    The two dumps of one program, compared, are item 1's counts.
cases25-with-pairs.kg.txt, cases25-without.kg.txt
    DEV-2223's 25 cases, beside the second declarations and without them.
gen.py.txt, gen-bare.py.txt, gen-run.sh.txt, gen-run-this.sh.txt, gen-cmp.py.txt
    The generator: run.sh N SEED gives N functions to kogo check and to
    kotlinc and prints those Kogo passes alone. gen-kogo-alone.txt: the 4
    of 24,300 that did.
probes-20.kg.txt, probes-shapes.kg.txt
    20 forms where Kotlin may narrow further than PR 487, and the three
    shapes of declaration. Each was run in kotlinc and resolved by both
    checkers with the dump.
review-crash.kg.txt, review-nil.kg.txt
    The Code review's items 1 and 2 on PR 487, as run here.
mutants-gen.py.txt, mutants-worker.sh.txt, mutants-results.txt
    120 conditions of the PR's diff, each broken alone, and what caught it.
cut-to-scope.patch.txt      against PR 487's head: the five forms past the
                            Scope taken out.
statements-only.patch.txt   against main: require, check, ensure,
                            ensureNotNull and val p = x ?: return narrow
                            as statements.
declarations.patch.txt, twins.go.txt
                            against main: the three declarations refused.
                            twins.go.txt is check/twins.go.
twins-with-count.go.txt     the same with KOGO_TWINS=all, which prints
                            every pair of one name, whatever its package.
