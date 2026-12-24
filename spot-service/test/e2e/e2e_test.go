package e2e_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	commonv1 "github.com/suprt/trading/proto/common/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	spotv1 "github.com/suprt/trading/proto/spot/v1"
)

func TestE2E_ViewMarkets_Authorized(t *testing.T) {
	client, cleanup := setupTestServer(t, []string{"USER"})
	defer cleanup()

	out, err := client.ViewMarkets(authCtx(t, "user-1", []string{"USER"}), &spotv1.ViewMarketsRequest{PageSize: 20})
	require.NoError(t, err)
	require.NotEmpty(t, out.Markets)
	// SOL/USDT требует TRADER — USER его не видит
	for _, m := range out.Markets {
		require.NotEqual(t, "SOL/USDT", m.Name)
	}
}

func TestE2E_ViewMarkets_Trader(t *testing.T) {
	client, cleanup := setupTestServer(t, []string{"TRADER"})
	defer cleanup()

	out, err := client.ViewMarkets(authCtx(t, "trader-1", []string{"TRADER"}), &spotv1.ViewMarketsRequest{PageSize: 20})
	require.NoError(t, err)

	names := make([]string, len(out.Markets))
	for i, m := range out.Markets {
		names[i] = m.Name
	}
	require.Contains(t, names, "BTC/USDT")
	require.Contains(t, names, "SOL/USDT") // TRADER видит SOL
}

func TestE2E_ViewMarkets_Unauthenticated(t *testing.T) {
	client, cleanup := setupTestServer(t, []string{"USER"})
	defer cleanup()

	// без токена — Unauthenticated (ViewMarkets больше не в whitelist)
	_, err := client.ViewMarkets(context.Background(), &spotv1.ViewMarketsRequest{PageSize: 20})
	require.Error(t, err)
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
}

func TestE2E_GetMarket_Public(t *testing.T) {
	client, cleanup := setupTestServer(t, []string{"USER"})
	defer cleanup()

	// GetMarket в whitelist — без токена
	out, err := client.ViewMarkets(authCtx(t, "user-1", []string{"USER"}), &spotv1.ViewMarketsRequest{PageSize: 20})
	require.NoError(t, err)
	require.NotEmpty(t, out.Markets)

	marketID := out.Markets[0].MarketId
	got, err := client.GetMarket(context.Background(), &spotv1.GetMarketRequest{
		MarketId: marketID,
	})
	require.NoError(t, err)
	require.Equal(t, marketID, got.Market.MarketId)
}

func TestE2E_CreateMarket_Forbidden(t *testing.T) {
	client, cleanup := setupTestServer(t, []string{"USER"})
	defer cleanup()

	ctx := authCtx(t, "user-1", []string{"USER"})

	_, err := client.CreateMarket(ctx, &spotv1.CreateMarketRequest{
		Name:           "TEST/USDT",
		RequiredRoles:  []commonv1.Role{commonv1.Role_ROLE_USER},
		Enabled:        true,
		IdempotencyKey: "00000000-0000-0000-0000-000000000005",
	})
	require.Error(t, err)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestE2E_CreateMarket_Success(t *testing.T) {
	client, cleanup := setupTestServer(t, []string{"ADMIN"})
	defer cleanup()

	ctx := authCtx(t, "admin-1", []string{"ADMIN"})

	out, err := client.CreateMarket(ctx, &spotv1.CreateMarketRequest{
		Name:           "NEW/USDT",
		RequiredRoles:  []commonv1.Role{commonv1.Role_ROLE_USER},
		Enabled:        true,
		IdempotencyKey: "00000000-0000-0000-0000-000000000005",
	})
	require.NoError(t, err)
	require.Equal(t, "NEW/USDT", out.Market.Name)
}

func TestE2E_DeleteMarket_Forbidden(t *testing.T) {
	client, cleanup := setupTestServer(t, []string{"USER"})
	defer cleanup()

	ctx := authCtx(t, "user-1", []string{"USER"})
	_, err := client.DeleteMarket(ctx, &spotv1.DeleteMarketRequest{
		MarketId: "00000000-0000-0000-0000-000000000000",
	})
	require.Error(t, err)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestE2E_CreateMarket_InvalidName(t *testing.T) {
	client, cleanup := setupTestServer(t, []string{"USER"})
	defer cleanup()

	ctx := authCtx(t, "user-1", []string{"USER"})

	_, err := client.CreateMarket(ctx, &spotv1.CreateMarketRequest{
		Name:          "TT",
		RequiredRoles: []commonv1.Role{commonv1.Role_ROLE_USER},
		Enabled:       true,
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestE2E_UpdateMarket_InvalidName(t *testing.T) {
	client, cleanup := setupTestServer(t, []string{"USER"})
	defer cleanup()

	ctx := authCtx(t, "user-1", []string{"USER"})
	n := "TT"
	e := true
	_, err := client.UpdateMarketDetails(ctx, &spotv1.UpdateMarketDetailsRequest{
		MarketId: "00000000-0000-0000-0000-000000000000",
		Name:     &n,
		Enabled:  &e,
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestE2E_CreateMarket_Idempotency(t *testing.T) {
	client, cleanup := setupTestServer(t, []string{"ADMIN"}) // fakeUserClient вернет ADMIN
	defer cleanup()

	ctx := authCtx(t, "admin-1", []string{"ADMIN"})
	// Прокидываем idempotency-key в metadata
	ctx = metadata.AppendToOutgoingContext(ctx, "idempotency-key", "market-idem-key-999")

	req := &spotv1.CreateMarketRequest{
		Name:           "SLL/USDT",
		RequiredRoles:  []commonv1.Role{commonv1.Role_ROLE_USER},
		Enabled:        true,
		IdempotencyKey: "00000000-0000-0000-0000-000000000005",
	}

	// 1. Первый вызов — должен создать рынок
	resp1, err := client.CreateMarket(ctx, req)
	require.NoError(t, err)
	require.NotEmpty(t, resp1.Market.MarketId)
	require.Equal(t, "SLL/USDT", resp1.Market.Name)

	// 2. Второй вызов с тем же ключом — должен вернуть тот же рынок из кэша
	resp2, err := client.CreateMarket(ctx, req)
	require.NoError(t, err)
	require.Equal(t, resp1.Market.MarketId, resp2.Market.MarketId, "Idempotency failed: got different market IDs")
	require.Equal(t, resp1.Market.CreatedAt, resp2.Market.CreatedAt) // Проверяем, что это тот же объект

	// 3. Проверяем, что в БД только один такой рынок
	// Для этого используем ListAllMarkets (так как ViewMarkets фильтрует по ролям)
	listCtx := authCtx(t, "admin-1", []string{"ADMIN"})
	listResp, err := client.ListAllMarkets(listCtx, &spotv1.ListAllMarketsRequest{
		IncludeDeleted:  true,
		IncludeDisabled: true,
		PageSize:        10,
	})
	require.NoError(t, err)

	var count int
	for _, m := range listResp.Markets {
		if m.Name == "SLL/USDT" {
			count++
		}
	}
	require.Equal(t, 1, count, "Expected exactly 1 market with name SLL/USDT, but found %d", count)
}

func TestE2E_ViewMarkets_Pagination(t *testing.T) {
	client, cleanup := setupTestServer(t, []string{"TRADER"})
	defer cleanup()

	ctx := authCtx(t, "trader-1", []string{"TRADER"})

	// В setup сидируется 2 рынка (BTC/USDT, SOL/USDT)
	// Делаем page_size=1
	page1, err := client.ViewMarkets(ctx, &spotv1.ViewMarketsRequest{PageSize: 1})
	require.NoError(t, err)
	require.Len(t, page1.Markets, 1)
	require.NotEmpty(t, page1.NextPageToken)

	page2, err := client.ViewMarkets(ctx, &spotv1.ViewMarketsRequest{
		PageSize:  1,
		PageToken: page1.NextPageToken,
	})
	require.NoError(t, err)
	require.Len(t, page2.Markets, 1)
	require.Empty(t, page2.NextPageToken)
}
