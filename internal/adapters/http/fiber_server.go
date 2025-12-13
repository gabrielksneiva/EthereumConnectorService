package httpadapter

import (
	"context"
	"encoding/hex"
	"math/big"
	"os"
	"strings"

	fiber "github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/google/uuid"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"EthereumConnectorService/internal/domain/entity"
	"EthereumConnectorService/internal/domain/service"
)

type FiberServer struct {
	app    *fiber.App
	logger *zap.Logger
	txSvc  *service.TransactionService
	addr   string
}

func NewFiberServer(logger *zap.Logger, txSvc *service.TransactionService) (*FiberServer, error) {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	app := fiber.New()

	// enable CORS so Swagger UI and external clients can call APIs from browser
	app.Use(cors.New(cors.Config{
		AllowOrigins: "*",
		AllowHeaders: "Origin, Content-Type, Accept, Authorization",
	}))

	// simple request logging
	app.Use(func(c *fiber.Ctx) error {
		// log method and path
		if logger != nil {
			logger.Sugar().Infow("http.request", "method", c.Method(), "path", c.Path())
		}
		return c.Next()
	})
	s := &FiberServer{app: app, logger: logger, txSvc: txSvc, addr: addr}

	api := app.Group("/v1")
	api.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})

	api.Post("/transaction", func(c *fiber.Ctx) error {
		var req struct {
			To    string `json:"to"`
			Value string `json:"value"`
			Data  string `json:"data,omitempty"`
		}
		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).SendString("invalid body")
		}

		id := uuid.NewString()
		var value *big.Int
		if req.Value != "" {
			v := new(big.Int)
			v.SetString(req.Value, 10)
			value = v
		}
		var dataBytes []byte
		if req.Data != "" {
			ds := strings.TrimPrefix(req.Data, "0x")
			if b, err := hex.DecodeString(ds); err == nil {
				dataBytes = b
			}
		}
		to := req.To
		tx := &entity.Transaction{ID: id, To: &to, Value: value, Data: dataBytes}
		if err := txSvc.CreateTransaction(context.Background(), tx); err != nil {
			logger.Error("create tx failed", zap.Error(err))
			return c.Status(fiber.StatusInternalServerError).SendString("create failed")
		}
		return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"id": id})
	})

	api.Get("/transaction/:id", func(c *fiber.Ctx) error {
		id := c.Params("id")
		if id == "" {
			return c.Status(fiber.StatusBadRequest).SendString("missing id")
		}
		t, err := txSvc.GetByID(context.Background(), id)
		if err != nil {
			logger.Error("get tx failed", zap.Error(err))
			return c.Status(fiber.StatusNotFound).SendString("not found")
		}
		return c.JSON(t)
	})

	// serve Swagger UI: prefer custom ./swagger files (index.html), fall back to generated ./docs
	app.Get("/swagger", func(c *fiber.Ctx) error {
		return c.Redirect("/swagger/")
	})

	app.Get("/swagger/*", func(c *fiber.Ctx) error {
		// requested path under /swagger/
		rel := c.Params("*")
		if rel == "" || rel == "/" {
			rel = "index.html"
		}
		// try custom swagger folder first, then generated docs
		candidates := []string{"./swagger/" + rel, "./docs/" + rel}
		for _, p := range candidates {
			if _, err := os.Stat(p); err == nil {
				return c.SendFile(p)
			}
		}
		return c.Status(fiber.StatusNotFound).SendString("not found")
	})

	return s, nil
}

func (s *FiberServer) Start(lc fx.Lifecycle) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			go func() {
				if err := s.app.Listen(s.addr); err != nil {
					s.logger.Error("fiber start failed", zap.Error(err))
				}
			}()
			s.logger.Info("fiber server started", zap.String("addr", s.addr))
			return nil
		},
		OnStop: func(ctx context.Context) error {
			if err := s.app.Shutdown(); err != nil {
				s.logger.Error("fiber shutdown failed", zap.Error(err))
			}
			s.logger.Info("fiber server stopped")
			return nil
		},
	})
}
