plugins {
    application
}

dependencies {
    implementation(project(":java:studio"))
}

application {
    mainClass = "follower.SpendingFollower"
}
