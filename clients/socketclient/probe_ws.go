//go:build ignore
package main
import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
	"github.com/gorilla/websocket"
)
func main() {
	base := "http://127.0.0.1:8090"
	if len(os.Args)>1 { base = strings.TrimRight(os.Args[1], "/") }
	u, _ := url.Parse(base + "/socket.io/?EIO=3&transport=websocket")
	u.Scheme = "ws"
	c, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
	if err != nil { panic(err) }
	defer c.Close()
	read := func() string {
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, msg, err := c.ReadMessage()
		if err != nil {
			fmt.Println("read err", err)
			return ""
		}
		s := string(msg)
		fmt.Println("<<", s)
		return s
	}
	readAll := func() {
		for i := 0; i < 5; i++ {
			if read() == "" {
				break
			}
		}
	}
	send := func(s string) { fmt.Println(">>", s); c.WriteMessage(websocket.TextMessage, []byte(s)) }
	read()
	send("40")
	time.Sleep(300 * time.Millisecond)
	readAll()
	join,_ := json.Marshal(map[string]string{"roomId":"lobby"})
	send(fmt.Sprintf(`42["joinRoom",%s]`, string(join)))
	time.Sleep(300 * time.Millisecond)
	readAll()
	msg,_ := json.Marshal(map[string]string{"roomId":"lobby","content":"hello"})
	send(fmt.Sprintf(`42["socketMessage",%s]`, string(msg)))
	time.Sleep(300 * time.Millisecond)
	readAll()
	chat,_ := json.Marshal(map[string]string{"roomId":"lobby","message":"hi"})
	send(fmt.Sprintf(`42["chat",%s]`, string(chat)))
	time.Sleep(500 * time.Millisecond)
	readAll()
}
