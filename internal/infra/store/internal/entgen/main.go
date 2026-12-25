// Command entgen generates the ent client from the schema package. Run it
// through go generate in the store package.
package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"

	"entgo.io/ent/entc"
	"entgo.io/ent/entc/gen"
)

//go:embed template/*.tmpl
var templates embed.FS

func main() {
	log.SetFlags(0)
	t := gen.MustParse(gen.NewTemplate("store").ParseFS(templates, "template/*.tmpl"))
	target, err := filepath.Abs("ent")
	if err != nil {
		log.Fatal("entgen: ", err)
	}
	if _, err := os.Stat("schema"); err != nil {
		log.Fatal("entgen: run in internal/infra/store: ", err)
	}
	err = entc.Generate("./schema", &gen.Config{
		Target:    target,
		Package:   "github.com/hongheshan-svg/aiiot/internal/infra/store/ent",
		Templates: []*gen.Template{t},
		// Row locks, which store.Share uses.
		Features: []gen.Feature{gen.FeatureLock},
	})
	if err != nil {
		log.Fatal("entgen: ", err)
	}
}
