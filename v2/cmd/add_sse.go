package cmd

import (
	"log"
	"os"

	"github.com/goaperture/goaperture/v2/templates"
	"github.com/spf13/cobra"
)

var sseCmd = &cobra.Command{
	Use:   "add-sse [name] [description]",
	Short: "Создать SSE-роут (сервер отправляет поток событий) в текущей папке",
	Long: `Создаёт в текущей папке файл <name>.go с заготовкой SSE-роута.

В отличие от обычного роута (запрос-ответ), SSE-роут возвращает
не единственный результат, а поток событий: клиент подписывается,
а сервер через функцию push отправляет ему Output по мере
поступления данных. Роут ещё не реализован в рантайме — заготовка
создаётся с прицелом на будущую поддержку.

Название и описание можно передать позиционными аргументами
или через флаги --name / --description:

  v2 add-sse Ticker "стримит тики каждую секунду"
  v2 add-sse -n Ticker -d "стримит тики каждую секунду"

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

		templates.CreateRoute(dir, name, description, true, "sse")
	},
}

func init() {
	rootCmd.AddCommand(sseCmd)

	sseCmd.Flags().StringP("name", "n", "", "Название роута (первый аргумент)")
	sseCmd.Flags().StringP("description", "d", "", "Описание роута (второй аргумент)")
	sseCmd.Flags().BoolP("test", "t", false, "Вызывать метод при тестировании")

}
