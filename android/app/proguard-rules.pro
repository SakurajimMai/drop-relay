# Keep kotlinx.serialization generated serializers
-keepattributes *Annotation*, InnerClasses
-dontnote kotlinx.serialization.AnnotationsKt
-keepclassmembers class kotlinx.serialization.json.** {
    *** Companion;
}
-keepclasseswithmembers class kotlinx.serialization.json.** {
    kotlinx.serialization.KSerializer serializer(...);
}
-keep,includedescriptorclasses class com.droprelay.**$$serializer { *; }
-keepclassmembers class com.droprelay.** {
    *** Companion;
}
-keepclasseswithmembers class com.droprelay.** {
    kotlinx.serialization.KSerializer serializer(...);
}

# Keep org.webrtc JNI entrypoints
-keep class org.webrtc.** { *; }
-dontwarn org.webrtc.**

# Keep ZXing core
-dontwarn com.google.zxing.**

# OkHttp / Okio
-dontwarn okhttp3.internal.platform.**
-dontwarn org.conscrypt.**
-dontwarn org.bouncycastle.**
-dontwarn org.openjsse.**
