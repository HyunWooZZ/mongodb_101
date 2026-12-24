// Settings shared by the studio library and every level program.
subprojects {
    repositories {
        // Google's mirror of Maven Central first: Maven Central answers HTTP
        // 429 when several CI jobs download dependencies at once.
        maven("https://maven-central.storage-download.googleapis.com/maven2/")
        mavenCentral()
    }

    pluginManager.withPlugin("java") {
        tasks.withType<JavaCompile>().configureEach {
            options.release = 25
            options.encoding = "UTF-8"
        }
    }

    // Programs run as several instances at once in a 16 GB Codespace, so
    // each JVM gets a small heap and a small collector.
    pluginManager.withPlugin("application") {
        extensions.configure<JavaApplication> {
            applicationDefaultJvmArgs = listOf("-Xmx128m", "-XX:+UseSerialGC")
        }
    }
}
