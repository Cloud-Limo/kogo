DEV-2223's probes, kept as they ran: text files, so that no task reads them.

probe.py FILE    gives each program of FILE (begun by a line "//// name")
                 to kogo check and prints PASS or the refusal's code.
                 a11 e5 e5b e10 lv m7 n9 nw nw2 p12 p13 th2 th3 w8 are its files
                 (i14 is the same with two packages a program);
                 s6 needs DATABASE_URL, a sql literal being checked.
variants.py      gives g3 to g7's programs to kogo check and to kotlinc,
                 and writes those that pass both as cases under
                 kotlin/builtins/hunt3v.
api6.py t6.py w6.py   edit examples/24_gates.kg, examples/35_mail_test.kg
                 and examples/34_work.kg, and give each edit to kogo check.
smart.py         counts Kotlin's smart-cast tests that reach kogo check.
gen-run.sh, gen-tocases.py   run kotlin/builtins/hunt3n/gen.py.txt.
prune.py         cut what kogo check refuses from the two old hunts' files.

Each was run from the repo's root with the binary at /tmp/kogo and the
script and its files in /tmp/work: the paths inside say so.

scan.patch       a throwaway detector, never merged: applied to check/, it
                 makes kogo check report (scan-f1, scan-f2, scan-f3) each
                 call where one fun fits and a second would fit were a
                 name narrowed or a literal inside an argument read as the
                 parameter wants, and each narrowed value of an Either.
                 It over-reports; what it does not report is clear.
                 scan-f2b is the rule finding 2's mend proposes, and
                 scan-f4 each use of an Either that binds, folds or
                 returns nothing.

mend5.patch      finding 5's mend as tried, two lines in check/api.go:
                 a gate whose call holds an Either is refused.
