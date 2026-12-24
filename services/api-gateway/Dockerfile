FROM eclipse-temurin:21.0.13.1_2-jdk-noble AS build
WORKDIR /src
COPY gradlew settings.gradle build.gradle ./
COPY gradle gradle
RUN ./gradlew --no-daemon dependencies --configuration runtimeClasspath
COPY src src
RUN ./gradlew --no-daemon bootJar

FROM eclipse-temurin:21.0.13.1_2-jre-noble
RUN useradd --uid 10001 --no-create-home app
WORKDIR /app
COPY --from=build /src/build/libs/app.jar app.jar
USER 10001
EXPOSE 8080
ENTRYPOINT ["java", "-XX:MaxRAMPercentage=50", "-jar", "app.jar"]
