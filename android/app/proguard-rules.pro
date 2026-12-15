# Retrofit + kotlinx.serialization mantienen serializadores generados.
-keepattributes Signature, *Annotation*, InnerClasses, EnclosingMethod
-keep class kotlinx.serialization.** { *; }
-keepclassmembers class kotlinx.serialization.json.** { *** Companion; }
