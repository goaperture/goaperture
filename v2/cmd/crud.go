package cmd

import (
	"github.com/goaperture/goaperture/v2/templates"
	"github.com/spf13/cobra"
)

type Method struct {
	Name        string
	Description string
}

var methods = []Method{
	{
		Name:        "Create",
		Description: "Создать ",
	},
	{
		Name:        "Get",
		Description: "Получить ",
	},
	{
		Name:        "Update",
		Description: "Обновить ",
	},
	{
		Name:        "Delete",
		Description: "Удалить ",
	},
}

var crudCmd = &cobra.Command{
	Use:   "crud [path] [name] [description]",
	Short: "Создать набор CRUD-роутов (Create/Get/Update/Delete) в указанной папке",
	Long: `Создаёт в указанной папке четыре роута — Create<Name>, Get<Name>,
Update<Name>, Delete<Name> — с заготовками обычных handler'ов.

Отличается от add-route тем, что принимает путь к папке первым
аргументом (роуты создаются там, а не в текущей папке), и создаёт
сразу весь набор CRUD-операций за один вызов:

  v2 crud api/users User "пользователь системы"

  → api/users/CreateUser.go  — Создать пользователь
  → api/users/GetUser.go     — Получить пользователь
  → api/users/UpdateUser.go  — Обновить пользователь
  → api/users/DeleteUser.go  — Удалить пользователь

К каждому описанию добавляется название операции, поэтому при
генерации документации роуты получают осмысленные описания.
Роуты регистрируются в проекте автоматически.`,
	Args: cobra.ExactArgs(3),
	Run: func(cmd *cobra.Command, args []string) {
		path, name, description := args[0], args[1], args[2]

		for _, method := range methods {
			templates.CreateRoute(path, method.Name+name, method.Description+description, true, "handler")
		}
	},
}

func init() {
	rootCmd.AddCommand(crudCmd)
}
