package cmd

import (
	"log"
	"os"

	"github.com/goaperture/goaperture/v2/templates"
	"github.com/spf13/cobra"
)

var addCmd = &cobra.Command{
	Use:   "add-route [name] [description]",
	Short: "Создать обычный роут (запрос-ответ) в текущей папке",
	Long: `Создаёт в текущей папке файл <name>.go с заготовкой обычного роута:
принимает Input, возвращает Output (классическая схема запрос-ответ).

Название и описание можно передать позиционными аргументами
или через флаги --name / --description:

  v2 add-route Hello "возвращает приветствие"
  v2 add-route -n Hello -d "возвращает приветствие"

Роут регистрируется в проекте автоматически — отдельно ничего
подключать не нужно.`,
	Args:  cobra.MaximumNArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		name, _ := cmd.Flags().GetString("name")
		if len(args) > 0 {
			name = args[0]
		}
		description, _ := cmd.Flags().GetString("description")
		if len(args) > 1 {
			description = args[1]
		}

		dir, err := os.Getwd()
		if err != nil {
			log.Fatal(err)
		}

		templates.CreateRoute(dir, name, description, true, "handler")
	},
}

func init() {
	rootCmd.AddCommand(addCmd)

	addCmd.Flags().StringP("name", "n", "", "Название роута (первый аргумент)")
	addCmd.Flags().StringP("description", "d", "", "Описание роута (второй аргумент)")
	addCmd.Flags().BoolP("test", "t", false, "Вызывать метод при тестировании")

}
