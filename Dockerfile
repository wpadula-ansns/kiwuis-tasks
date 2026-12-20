# Etap deweloperski: kompilator Go i kod źródłowy
FROM golang:1.27 AS dev
WORKDIR /src
# Program bez bibliotek systemowych, uruchomi się na każdym obrazie bazowym
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Dwa programy: app (Studentownia) i hub (serwer w sali, uruchamia go prowadzący)
RUN go build -o /out/ ./cmd/...

# Etap końcowy: skompilowane programy i curl do sprawdzania sieci
FROM ubuntu:26.04 AS final
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl \
 && rm -rf /var/lib/apt/lists/*
COPY --from=dev /out/ /usr/local/bin/
WORKDIR /app
USER 1000:1000
EXPOSE 8080
ENTRYPOINT ["app"]
CMD ["serve"]
