// Writes receivers_gen.go: the names Kotlin finds on an implicit this of
// each type the prelude declares, before a top-level declaration of the
// application's: the type's members, and the extensions of Kotlin's
// library on it. Made again with
//
//   mise exec -- kotlinc check/receivers.kt -cp $ARROW -d kotlin/_work/receivers.jar
//   mise exec -- kotlin -cp kotlin/_work/receivers.jar:$ARROW ReceiversKt | gofmt > check/receivers_gen.go
//
// where $ARROW is the jar mise-tasks/kotlin fetches. A member is what
// kotlinc's reflection lists as public, for a Java class its public functions
// under Kotlin's names for them (BigDecimal's longValue is toLong), as
// members.kt has them, with a property x for each getX() of no
// parameter and isX for each boolean isX(), as Kotlin reads them and
// only the JVM's reflection shows. An extension is a
// public static method of a file class in a package Kotlin imports by
// default (and arrow.core, for Either), whose first parameter takes the
// type and is not Object, read through kotlinFunction: kept if Kotlin
// sees an extension receiver, it is public and the receiver is no
// Mutable* collection, by its Kotlin name (max, not maxOrThrow). One
// kotlinFunction cannot read (an extension property's getter, some of
// Arrow's) is kept as the JVM shows it: a getX of that parameter alone
// is a property x.
import arrow.core.Either
import java.lang.reflect.Method
import java.lang.reflect.Modifier
import java.util.jar.JarFile
import kotlin.reflect.KClass
import kotlin.reflect.KParameter
import kotlin.reflect.KProperty
import kotlin.reflect.KVisibility
import kotlin.reflect.full.memberFunctions
import kotlin.reflect.jvm.kotlinFunction

val types: List<Pair<String, Class<*>>> = listOf(
    "Boolean" to Boolean::class.javaObjectType, "ByteArray" to ByteArray::class.java, "Char" to Char::class.javaObjectType,
    "Clock" to java.time.Clock::class.java, "DayOfWeek" to java.time.DayOfWeek::class.java,
    "Decimal" to java.math.BigDecimal::class.java, "Double" to Double::class.javaObjectType,
    "Duration" to java.time.Duration::class.java, "Either" to Either::class.java,
    "Either.Left" to Either.Left::class.java, "Either.Right" to Either.Right::class.java,
    "Enum" to java.lang.Enum::class.java, "Instant" to java.time.Instant::class.java,
    "Int" to Int::class.javaObjectType, "List" to List::class.java,
    "LocalDate" to java.time.LocalDate::class.java, "LocalTime" to java.time.LocalTime::class.java,
    "Long" to Long::class.javaObjectType, "Map" to Map::class.java,
    "MatchResult" to MatchResult::class.java, "Pair" to Pair::class.java,
    "Re2" to Regex::class.java, "Set" to Set::class.java, "String" to String::class.java,
    "TemporalAdjuster" to java.time.temporal.TemporalAdjuster::class.java, "Triple" to Triple::class.java,
    "Uuid" to kotlin.uuid.Uuid::class.java,
    "ZoneId" to java.time.ZoneId::class.java, "ZonedDateTime" to java.time.ZonedDateTime::class.java,
)

// Kotlin's own names for JVM classes, whose JVM methods Kotlin does not
// show (List.add), and the names it hides, as members.kt has them.
val mapped = setOf<Class<*>>(Boolean::class.javaObjectType, ByteArray::class.java, Char::class.javaObjectType, Double::class.javaObjectType,
    Int::class.javaObjectType, Long::class.javaObjectType, String::class.java, List::class.java, Map::class.java,
    Set::class.java, java.lang.Enum::class.java)
val hidden = mapOf(
    "List" to setOf("reversed", "getFirst", "getLast"),
    "Enum" to setOf("clone", "getDeclaringClass"),
    "DayOfWeek" to Enum::class.members.map { it.name }.toSet() + java.lang.Enum::class.java.methods.map { it.name },
)

val packages = setOf("kotlin", "kotlin/collections", "kotlin/comparisons", "kotlin/io", "kotlin/ranges",
    "kotlin/sequences", "kotlin/text", "kotlin/jvm", "kotlin/uuid", "arrow/core")

fun getter(name: String, params: Int): String? =
    if (params == 0 && name.length > 3 && name.startsWith("get") && name[3].isUpperCase())
        name[3].lowercase() + name.substring(4) else null

fun fileClasses(anchor: Class<*>): List<Class<*>> {
    val jar = JarFile(anchor.protectionDomain.codeSource.location.toURI().path)
    return jar.entries().toList().map { it.name }.filter { n ->
        n.endsWith(".class") && '$' !in n && n.substringBeforeLast('/') in packages &&
            (n.endsWith("Kt.class") || "Kt__" in n)
    }.map { Class.forName(it.removeSuffix(".class").replace('/', '.'), false, anchor.classLoader) }
}

fun takes(m: Method, t: Class<*>): Boolean {
    val p = m.parameterTypes.firstOrNull() ?: return false
    if (p == Any::class.java) return false
    val prim = t.kotlin.javaPrimitiveType
    return p.isAssignableFrom(t) || (prim != null && p == prim)
}

fun main() {
    val files = fileClasses(Unit::class.java) + fileClasses(Either::class.java)
    val statics = files.flatMap { it.declaredMethods.toList() }.filter {
        Modifier.isStatic(it.modifiers) && Modifier.isPublic(it.modifiers) && !it.isSynthetic &&
            !it.isBridge && '$' !in it.name && '-' !in it.name
    }
    println("// Code generated by receivers.kt; DO NOT EDIT.\n\npackage check\n")
    println("// kotlinReceivers are the names Kotlin finds on an implicit this of each\n// type, by the type's name in the prelude, funs and vals apart: its\n// members and its library's extensions. Enum is every enum class.")
    println("var kotlinReceivers = map[string][2][]string{")
    for ((name, t) in types) {
        val funs = sortedSetOf<String>()
        val vals = sortedSetOf<String>()
        val k: KClass<*> = t.kotlin
        if (t.isAnnotationPresent(Metadata::class.java) || t in mapped) {
            val unsupported = k.members.filter { m ->
                m.annotations.any { "not fully supported by Kotlin compiler" in it.toString() }
            }.map { it.name }.toSet()
            for (m in k.members) {
                if (m.name in unsupported || m.name in hidden[name].orEmpty() || m.visibility != KVisibility.PUBLIC) continue
                if (m is KProperty<*>) vals += m.name else funs += m.name
            }
        } else {
            funs += k.memberFunctions.filter { it.visibility == KVisibility.PUBLIC && it.name !in hidden[name].orEmpty() }.map { it.name }
            for (m in t.methods) {
                if (Modifier.isStatic(m.modifiers) || m.name !in funs) continue
                getter(m.name, m.parameterCount)?.let { vals += it }
                if (m.parameterCount == 0 && m.name.length > 2 && m.name.startsWith("is") && m.name[2].isUpperCase() &&
                    m.returnType == Boolean::class.javaPrimitiveType) vals += m.name
            }
        }
        for (m in statics) {
            if (!takes(m, t)) continue
            val kf = runCatching { m.kotlinFunction }.getOrNull()
            if (kf == null) {
                val v = getter(m.name, m.parameterCount - 1)
                if (v != null) vals += v else funs += m.name
                continue
            }
            val r = kf.parameters.firstOrNull { it.kind == KParameter.Kind.EXTENSION_RECEIVER } ?: continue
            if (kf.visibility != KVisibility.PUBLIC || r.type.toString().startsWith("kotlin.collections.Mutable")) continue
            funs += kf.name
        }
        fun list(s: Set<String>) = s.joinToString(", ") { "\"$it\"" }
        println("\t\"$name\": {{" + list(funs) + "}, {" + list(vals) + "}},")
    }
    println("}")
}
