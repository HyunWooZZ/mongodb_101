// The part of Partition Studio learners do not write, for Java programs.
plugins {
    `java-library`
}

dependencies {
    // A request's fields are an org.bson.Document, ready to be stored.
    api(libs.mongodb.driver)
    // The driver logs through SLF4J; simplelogger.properties keeps it quiet.
    runtimeOnly(libs.slf4j.simple)

    testImplementation(platform(libs.junit.bom))
    testImplementation(libs.junit.jupiter)
    testRuntimeOnly(libs.junit.launcher)
}

tasks.test {
    useJUnitPlatform()
}
