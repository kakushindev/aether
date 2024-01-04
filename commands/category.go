package commands

var Categories []Category

type Category interface {
	Commands() *[]Command
}

func RegisterCategory(category Category) {
	Categories = append(Categories, category)
}
