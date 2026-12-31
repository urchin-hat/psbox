FROM golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -buildvcs=false -o /out/psbox ./cmd/psbox

FROM mcr.microsoft.com/dotnet/sdk:10.0-noble@sha256:20ea3ff66cb468380b277c332b64cf816a385e44179a11f43fbd9385de4b0f60
COPY --from=build /out/psbox /usr/local/bin/psbox
COPY --from=build /src /workspace
WORKDIR /workspace
ENTRYPOINT ["pwsh", "-NoLogo", "-NoProfile"]
