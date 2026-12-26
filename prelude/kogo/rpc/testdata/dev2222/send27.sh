#!/bin/bash
# what, then curl's arguments
U=http://127.0.0.1:18727/rpc/whoAmI
send() { what=$1; shift; printf '%s -> ' "$what"; curl -s -o /tmp/body -w '%{http_code} ' -X POST -H 'Content-Type: application/json' "$@" $U; head -c 120 /tmp/body; echo; }
P='X-Forwarded-Proto: https'
H='Host: shop.example'
S='Cookie: SID=00000000-0000-0000-0000-00000000000a'
T='X-CSRF-Token: live token'
send "our own page, https"                      -H "$H" -H "$P" -H 'Origin: https://shop.example' -H 'Sec-Fetch-Site: same-origin'
send "our own page with its session and token"  -H "$H" -H "$P" -H 'Origin: https://shop.example' -H 'Sec-Fetch-Site: same-origin' -H "$S" -H "$T"
send "our own page, session, no token"          -H "$H" -H "$P" -H 'Origin: https://shop.example' -H 'Sec-Fetch-Site: same-origin' -H "$S"
send "our own page, session, wrong token"       -H "$H" -H "$P" -H 'Origin: https://shop.example' -H 'Sec-Fetch-Site: same-origin' -H "$S" -H 'X-CSRF-Token: old token'
send "another site's page"                      -H "$H" -H "$P" -H 'Origin: https://evil.example' -H 'Sec-Fetch-Site: cross-site' -H "$S" -H "$T"
send "another site's page, an old browser (no Sec-Fetch-Site)" -H "$H" -H "$P" -H 'Origin: https://evil.example' -H "$S" -H "$T"
send "another site, lying same-origin (no browser does)" -H "$H" -H "$P" -H 'Origin: https://evil.example' -H 'Sec-Fetch-Site: same-origin'
send "a sibling host's page"                    -H "$H" -H "$P" -H 'Origin: https://evil.shop.example' -H 'Sec-Fetch-Site: same-site' -H "$S" -H "$T"
send "a sibling host, an old browser"           -H "$H" -H "$P" -H 'Origin: https://evil.shop.example' -H "$S" -H "$T"
send "a host that begins with ours"             -H "$H" -H "$P" -H 'Origin: https://shop.example.evil.net'
send "a host that ends with ours"               -H "$H" -H "$P" -H 'Origin: https://notshop.example'
send "our host on another port"                 -H "$H" -H "$P" -H 'Origin: https://shop.example:8443'
send "our host with the default port written"   -H "$H" -H "$P" -H 'Origin: https://shop.example:443'
send "our host in upper case"                   -H "$H" -H "$P" -H 'Origin: https://SHOP.example'
send "our host with a slash after"              -H "$H" -H "$P" -H 'Origin: https://shop.example/'
send "our host with a dot after"                -H "$H" -H "$P" -H 'Origin: https://shop.example.'
send "our host with userinfo"                   -H "$H" -H "$P" -H 'Origin: https://shop.example@evil.example'
send "Origin null, same-origin"                 -H "$H" -H "$P" -H 'Origin: null' -H 'Sec-Fetch-Site: same-origin'
send "Origin null, none"                        -H "$H" -H "$P" -H 'Origin: null' -H 'Sec-Fetch-Site: none'
send "Origin empty"                             -H "$H" -H "$P" -H 'Origin;'
send "our page served over plain http (a man in the middle), to https" -H "$H" -H "$P" -H 'Origin: http://shop.example' -H 'Sec-Fetch-Site: cross-site' -H "$S" -H "$T"
send "the same, an old browser"                 -H "$H" -H "$P" -H 'Origin: http://shop.example' -H "$S" -H "$T"
send "a plain-http client, no proxy header, http Origin" -H "$H" -H 'Origin: http://shop.example'
send "a plain-http client, https Origin"        -H "$H" -H 'Origin: https://shop.example'
send "proto in upper case"                      -H "$H" -H 'X-Forwarded-Proto: HTTPS' -H 'Origin: https://shop.example'
send "two proto headers, http then https"       -H "$H" -H 'X-Forwarded-Proto: http' -H 'X-Forwarded-Proto: https' -H 'Origin: https://shop.example'
send "two proto values in one header"           -H "$H" -H 'X-Forwarded-Proto: https, http' -H 'Origin: https://shop.example'
send "a client that names its own Host, Origin to match" -H 'Host: evil.example' -H "$P" -H 'Origin: https://evil.example' -H 'Sec-Fetch-Site: same-origin'
send "the same with our session, no token"      -H 'Host: evil.example' -H "$P" -H 'Origin: https://evil.example' -H "$S"
send "the same with our session and its token"  -H 'Host: evil.example' -H "$P" -H 'Origin: https://evil.example' -H "$S" -H "$T"
send "Host with a port, Origin without"         -H 'Host: shop.example:443' -H "$P" -H 'Origin: https://shop.example'
send "Host in upper case, Origin lower"         -H 'Host: SHOP.example' -H "$P" -H 'Origin: https://shop.example'
send "no Origin, no Sec-Fetch-Site (no browser)" -H "$H" -H "$P"
send "no Origin, cross-site"                    -H "$H" -H "$P" -H 'Sec-Fetch-Site: cross-site'
send "no Origin, same-site"                     -H "$H" -H "$P" -H 'Sec-Fetch-Site: same-site'
send "Sec-Fetch-Site in upper case"             -H "$H" -H "$P" -H 'Sec-Fetch-Site: SAME-ORIGIN' -H 'Origin: https://shop.example'
send "Sec-Fetch-Site twice, same-origin first"  -H "$H" -H "$P" -H 'Sec-Fetch-Site: same-origin' -H 'Sec-Fetch-Site: cross-site' -H 'Origin: https://shop.example'
send "Origin twice, ours first"                 -H "$H" -H "$P" -H 'Origin: https://shop.example' -H 'Origin: https://evil.example'
send "Origin twice, ours last"                  -H "$H" -H "$P" -H 'Origin: https://evil.example' -H 'Origin: https://shop.example'
send "an extra of the settings"                 -H "$H" -H "$P" -H 'Origin: https://extra.example' -H 'Sec-Fetch-Site: same-origin'
send "an extra, cross-site"                     -H "$H" -H "$P" -H 'Origin: https://extra.example' -H 'Sec-Fetch-Site: cross-site'
send "a cookie that is no UUID"                 -H "$H" -H "$P" -H 'Cookie: SID=zzz'
send "an expired session, its token"            -H "$H" -H "$P" -H 'Cookie: SID=00000000-0000-0000-0000-00000000000b' -H 'X-CSRF-Token: old token'
send "an expired session, no token"             -H "$H" -H "$P" -H 'Cookie: SID=00000000-0000-0000-0000-00000000000b'
send "two SID cookies, a stranger's first, ours second, our token" -H "$H" -H "$P" -H 'Cookie: SID=00000000-0000-0000-0000-00000000000c; SID=00000000-0000-0000-0000-00000000000a' -H "$T"
send "two SID cookies, junk first"              -H "$H" -H "$P" -H 'Cookie: SID=junk; SID=00000000-0000-0000-0000-00000000000a'
send "the session's id in upper case, token"    -H "$H" -H "$P" -H 'Cookie: SID=00000000-0000-0000-0000-00000000000A' -H "$T"
send "the session in a cookie named sid"        -H "$H" -H "$P" -H 'Cookie: sid=00000000-0000-0000-0000-00000000000a'
send "a token with a space after"               -H "$H" -H "$P" -H "$S" -H 'X-CSRF-Token: live token '
send "a token not UTF-8"                        -H "$H" -H "$P" -H "$S" -H $'X-CSRF-Token: \xff'
send "an Origin not UTF-8"                      -H "$H" -H "$P" -H $'Origin: \xff'
printf 'a preflight from another site -> '; curl -s -o /tmp/body -w '%{http_code} ' -X OPTIONS -H "$H" -H "$P" -H 'Origin: https://evil.example' -H 'Sec-Fetch-Site: cross-site' -H 'Access-Control-Request-Method: POST' -H 'Access-Control-Request-Headers: content-type' -D /tmp/hdrs $U; head -c 80 /tmp/body; echo; grep -i 'access-control' /tmp/hdrs || echo '  (no Access-Control header in the answer)'
printf 'a form post from another site, text/plain -> '; curl -s -o /tmp/body -w '%{http_code} ' -X POST -H "$H" -H "$P" -H 'Content-Type: text/plain' -H 'Origin: https://evil.example' -H 'Sec-Fetch-Site: cross-site' -H "$S" $U; head -c 80 /tmp/body; echo
printf 'a form post, no Origin, no Sec-Fetch-Site, text/plain -> '; curl -s -o /tmp/body -w '%{http_code} ' -X POST -H "$H" -H "$P" -H 'Content-Type: text/plain' -H "$S" $U; head -c 80 /tmp/body; echo
printf 'a GET from another site (an image) -> '; curl -s -o /tmp/body -w '%{http_code} ' -H "$H" -H "$P" -H 'Sec-Fetch-Site: cross-site' -H "$S" $U; head -c 80 /tmp/body; echo
printf 'signOut from another site, old browser, session -> '; curl -s -o /tmp/body -w '%{http_code} ' -X POST -H 'Content-Type: application/json' -H "$H" -H "$P" -H 'Origin: https://evil.example' -H "$S" http://127.0.0.1:18727/rpc/signOut; head -c 80 /tmp/body; echo
