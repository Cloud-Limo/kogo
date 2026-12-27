# Security

Report a hole in Kogo in private, by GitHub's form:
["Report a vulnerability"](https://github.com/Cloud-Limo/kogo/security/advisories/new).
Do not open a pull request for it, since the repository is public.

Say what you ran, on which commit, and what came back.

In scope: the checker and the emitter (a program that passes `kogo check`
and should not), the SQL pass, the server and the runner in `prelude/`,
and what the build pulls in. An application built on Kogo is its owner's.

Kogo has no releases: a fix lands on `main`, and an application takes it
by moving its pin.
