FROM golang:1.21-alpine as build-stage

WORKDIR /tmp/build

COPY . .

# Build the project
RUN go build .

FROM alpine:3

LABEL name "aether"
LABEL maintainer "Satou Fuyuki <satoufuyuki@proton.me>"

WORKDIR /app

# Install needed deps
RUN apk add --no-cache tini

COPY --from=build-stage /tmp/build/aether main

ENTRYPOINT ["tini", "--"]
CMD ["/app/main"]