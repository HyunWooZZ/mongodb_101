plugins {
    application
}

dependencies {
    implementation(project(":java:studio"))
}

application {
    mainClass = "market.TradeService"
}
