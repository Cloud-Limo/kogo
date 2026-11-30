package word1
class Http
class Tx
class Db { fun <A> tx(block: (Tx) -> A): A = block(Tx()) }
fun sendRefund(http: Http, id: String, amount: Long): Long = amount
fun owed(tx: Tx, id: String): Long = 1
fun markRefunded(tx: Tx, id: String) {}
fun announce(message: String) {}
fun ring() {
    action announce("ring")
}
