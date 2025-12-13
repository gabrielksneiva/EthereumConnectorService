package main

import (
	pg "EthereumConnectorService/internal/adapters/postgres"
	"EthereumConnectorService/internal/app"

	"go.uber.org/fx"
)

func main() {
	fx.New(app.Modules, pg.MigrateModule).Run()

}
