package block
class Http
class Tx
class Db { fun <A> tx(block: (Tx) -> A): A = block(Tx()) }
fun sendRefund(http: Http, id: String, amount: Long): Long = amount
fun owed(tx: Tx, id: String): Long = 1
fun markRefunded(tx: Tx, id: String) {}
fun <A> act(block: () -> A): A = block()
fun refund(db: Db, http: Http, id: String) {
    val amount = db.tx { tx -> owed(tx, id) }
    act { sendRefund(http, id, amount) }
    db.tx { tx -> markRefunded(tx, id) }
}
