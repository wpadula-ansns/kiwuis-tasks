# Etap deweloperski: kompilator Go i kod źródłowy
FROM golang:1.27 AS dev
WORKDIR /src
# Program bez bibliotek systemowych, uruchomi się na każdym obrazie bazowym
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o /out/app ./cmd/app

# Etap końcowy: skompilowany program i curl do sprawdzania sieci
FROM ubuntu:26.04 AS final
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl \
 && rm -rf /var/lib/apt/lists/*
COPY --from=dev /out/app /usr/local/bin/app
WORKDIR /app
RUN mkdir pobrane && chown 1000:1000 pobrane
USER 1000:1000
EXPOSE 8080
ENTRYPOINT ["app"]
CMD ["serve"]
