package admin

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGroupListImagePrice8KPreservesNullAndZero(t *testing.T) {
	svc := newStubAdminService()
	oldPrice, zero, price := 0.125, 0.0, 0.12345678
	svc.groups = []service.Group{
		{ID: 1, ImagePrice4K: &oldPrice},
		{ID: 2, ImagePrice8K: &zero},
		{ID: 3, ImagePrice8K: &price},
	}
	router := gin.New()
	router.GET("/groups", NewGroupHandler(svc, nil, nil).List)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/groups", nil))
	require.Equal(t, http.StatusOK, res.Code)
	items := gjson.GetBytes(res.Body.Bytes(), "data.items").Array()
	require.Len(t, items, 3)
	require.Equal(t, oldPrice, items[0].Get("image_price_4k").Float())
	require.Equal(t, "null", items[0].Get("image_price_8k").Raw)
	require.Equal(t, "0", items[1].Get("image_price_8k").Raw)
	require.Equal(t, price, items[2].Get("image_price_8k").Float())
}
