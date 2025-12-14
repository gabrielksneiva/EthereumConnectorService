package httpadapter

import (
	"context"
	"encoding/hex"
	"encoding/json"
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
	var raw map[string]interface{}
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
		// if client sent numeric JSON (e.g. 0.05) BodyParser may leave req.Value empty string;
		// try to decode raw body and accept numeric value as ETH decimal
		var value *big.Int
		if err := json.Unmarshal(c.Body(), &raw); err == nil {
			if rv, ok := raw["value"]; ok {
				switch v := rv.(type) {
				case float64:
					// treat numeric as ETH decimal and convert to wei
					r := new(big.Rat)
					r.SetFloat64(v)
					mul := new(big.Rat).SetInt(big.NewInt(1000000000000000000))
					r.Mul(r, mul)
					num := new(big.Int).Set(r.Num())
					den := r.Denom()
					num.Quo(num, den)
					value = num
				case int:
					value = big.NewInt(int64(v))
				case int64:
					value = big.NewInt(v)
				case string:
					// string handled above, but in case of unexpected path
					vv := new(big.Int)
					if _, ok := vv.SetString(v, 10); ok {
						value = vv
					}
				}
			}
		}
		var req struct {
			To       string `json:"to"`
			Value    string `json:"value"`
			Data     string `json:"data,omitempty"`
			Chain    string `json:"chain,omitempty"`
			ChainID  string `json:"chain_id,omitempty"`
			Gas      uint64 `json:"gas,omitempty"`
			GasPrice string `json:"gas_price,omitempty"` // decimal wei string
			// EIP-1559 fields (decimal wei strings)
			MaxPriorityFeePerGas string `json:"max_priority_fee_per_gas,omitempty"`
			MaxFeePerGas         string `json:"max_fee_per_gas,omitempty"`
		}
		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).SendString("invalid body")
		}

		id := uuid.NewString()
		if req.Value != "" {
			// support two formats:
			// - decimal ETH like "0.05" (treated as ETH and converted to wei)
			// - integer wei string like "1000000000000000000"
			if strings.ContainsAny(req.Value, ".eE") {
				// parse as rational ETH amount and convert to wei precisely
				r := new(big.Rat)
				if _, ok := r.SetString(req.Value); ok {
					// multiply by 1e18 to get wei
					mul := new(big.Rat).SetInt(big.NewInt(1000000000000000000))
					r.Mul(r, mul)
					// integer part = Num / Denom
					num := new(big.Int).Set(r.Num())
					den := r.Denom()
					num.Quo(num, den)
					value = num
				} else {
					// fallback to zero
					value = big.NewInt(0)
				}
			} else {
				v := new(big.Int)
				if _, ok := v.SetString(req.Value, 10); ok {
					value = v
				} else {
					value = big.NewInt(0)
				}
			}
		}
		var dataBytes []byte
		if req.Data != "" {
			ds := strings.TrimPrefix(req.Data, "0x")
			if b, err := hex.DecodeString(ds); err == nil {
				dataBytes = b
			}
		}
		to := req.To
		// determine sender address from configured wallet signer, if available.
		var fromAddr string
		if txSvc != nil {
			if addr, err := txSvc.SignerAddress(context.Background()); err == nil {
				fromAddr = addr
			} else {
				if logger != nil {
					logger.Sugar().Infow("no signer available; leaving From empty", "error", err)
				}
			}
		}

		tx := &entity.Transaction{ID: id, From: fromAddr, To: &to, Value: value, Data: dataBytes, Chain: req.Chain}

		// try to populate nonce from chain (non-fatal)
		if fromAddr != "" && txSvc != nil {
			if n, err := txSvc.NextNonce(context.Background(), fromAddr); err == nil {
				tx.Nonce = n
			} else {
				if logger != nil {
					logger.Sugar().Infow("nonce.lookup.failed", "error", err)
				}
			}
		}
		if req.ChainID != "" {
			cid := new(big.Int)
			if _, ok := cid.SetString(req.ChainID, 10); ok {
				tx.ChainID = cid
			}
		}
		// optional gas and gas_price provided by client
		if req.Gas != 0 {
			tx.Gas = req.Gas
		}
		if req.GasPrice != "" {
			gp := new(big.Int)
			if _, ok := gp.SetString(req.GasPrice, 10); ok {
				tx.GasPrice = gp
			}
		}

		// parse optional EIP-1559 fields
		if req.MaxPriorityFeePerGas != "" {
			mp := new(big.Int)
			if _, ok := mp.SetString(req.MaxPriorityFeePerGas, 10); ok {
				tx.MaxPriorityFeePerGas = mp
			}
		}
		if req.MaxFeePerGas != "" {
			mf := new(big.Int)
			if _, ok := mf.SetString(req.MaxFeePerGas, 10); ok {
				tx.MaxFeePerGas = mf
			}
		}

		// If no fee info provided at all, ensure a minimal non-zero tip so node doesn't reject
		if tx.GasPrice == nil && tx.MaxPriorityFeePerGas == nil && tx.MaxFeePerGas == nil {
			tx.GasPrice = big.NewInt(1)
		}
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

	// Account info: balance and pending nonce
	api.Get("/account/:address", func(c *fiber.Ctx) error {
		addr := c.Params("address")
		if addr == "" {
			return c.Status(fiber.StatusBadRequest).SendString("missing address")
		}
		var balanceStr string
		var nonce uint64
		if txSvc != nil {
			if bal, err := txSvc.Balance(context.Background(), addr); err == nil {
				balanceStr = bal.String()
			} else {
				if logger != nil {
					logger.Sugar().Infow("balance.lookup.failed", "error", err, "addr", addr)
				}
			}
			if n, err := txSvc.NextNonce(context.Background(), addr); err == nil {
				nonce = n
			} else {
				if logger != nil {
					logger.Sugar().Infow("nonce.lookup.failed", "error", err, "addr", addr)
				}
			}
		} else {
			return c.Status(fiber.StatusInternalServerError).SendString("service not available")
		}
		return c.JSON(fiber.Map{"address": addr, "balance": balanceStr, "nonce": nonce})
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
