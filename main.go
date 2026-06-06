package main

import (
	"flag"
	"log"
	"os"

	_ "keel-code/middlewares/middlewareregistry"
	_ "keel-code/services/otpservice"
	_ "keel-code/services/ssoservice"
	_ "keel-code/services/websocketservice"

	"github.com/glodb/keel"
)

func main() {
	fs := flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
	env := fs.String("env", "DEV", "deployment environment (e.g. DEV, STAGING, PROD)")
	service := fs.String("con", "SSOSERVICE", "service name")
	// Ignore errors so debugger/IDE flags like -con don't crash startup
	_ = fs.Parse(os.Args[1:])

	if err := keel.Boot(*env, *service); err != nil {
		log.Fatalf("keel.Boot failed: %v", err)
	}
}
