module fast-window-folders-backend

go 1.22

require (
	fast-window-folders-control v0.0.0
	github.com/gorilla/websocket v1.5.3
	golang.org/x/net v0.31.0
)

require golang.org/x/text v0.20.0

replace fast-window-folders-control => ../control
