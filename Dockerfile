# Etap deweloperski: kompilator Go i kod źródłowy
FROM golang:1.27 AS dev
WORKDIR /src
# Program bez bibliotek systemowych, uruchomi się na każdym obrazie bazowym
ENV CGO_ENABLED=0
COPY . .
RUN go build -o /out/app ./cmd/app

# Etap końcowy: tylko skompilowany program
FROM ubuntu:26.04
COPY --from=dev /out/app /usr/local/bin/app
# Certyfikaty urzędów certyfikacji z etapu deweloperskiego, bo ubuntu ich nie ma, a bez nich połączenia HTTPS kończą się błędem
COPY --from=dev /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
# Katalog roboczy aplikacji, w nim powstaje katalog pobrane/ z plikami z API
WORKDIR /app
# Katalog pobrane/ należy do użytkownika 1000, żeby aplikacja mogła w nim zapisywać
RUN mkdir pobrane && chown 1000:1000 pobrane
# Aplikacja działa jako użytkownik 1000, a nie root, bo:
# - proces przejęty przez atakującego nie ma uprawnień administratora w kontenerze,
# - pliki zapisane w katalogu zamontowanym z komputera (wolumin bind) należą
#   do pierwszego użytkownika w WSL i Ubuntu, który ma właśnie UID 1000.
USER 1000:1000
EXPOSE 8080
ENTRYPOINT ["app"]
CMD ["serve"]
