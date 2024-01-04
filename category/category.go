package category

import (
	"github.com/kakushindev/aether/commands"
)

var Categories []Category

type Category interface {
	Commands() *[]commands.Command
}

func RegisterCategory(category Category) {
	Categories = append(Categories, category)
}
