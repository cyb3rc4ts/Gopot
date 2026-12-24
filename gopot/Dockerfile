FROM golang:1.22-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /gopot .

FROM alpine:3.20
RUN adduser -D -u 10001 gopot && mkdir /data && chown gopot /data
COPY --from=build /gopot /usr/local/bin/gopot
USER gopot
EXPOSE 2121 2323 8080
ENTRYPOINT ["gopot", "-host", "0.0.0.0", "-log", "/data/events.jsonl"]
