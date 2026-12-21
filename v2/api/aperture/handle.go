package aperture

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/goaperture/goaperture/v2/api/client"
	"github.com/goaperture/goaperture/v2/api/collector"
	"github.com/goaperture/goaperture/v2/api/tstree"
)

func Handle[I Input, O Output](route *Route[I, O]) Switch {
	return Switch{
		Handler: mainHandler(route),
		DirectCall: func(ctx context.Context, input any) (any, error) {
			v, ok := input.(I)
			if !ok {
				expected := reflect.TypeOf((*I)(nil)).Elem()
				return nil, fmt.Errorf("aperture: invalid input type: expected %s, got %T", expected, input)
			}

			return route.Handler(ctx, v), nil
		},
		DirectCallJSON: func(ctx context.Context, input []byte) (any, error) {
			var v I
			if len(input) > 0 {
				if err := json.Unmarshal(input, &v); err != nil {
					return nil, fmt.Errorf("aperture: invalid input: %w", err)
				}
			}

			return route.Handler(ctx, v), nil
		},
		PrepareCall: func(token string, reg *tstree.Registry, types Types) collector.RouteDump {
			ctx := client.WithToken(context.TODO(), token)

			var cll = collector.Collector[I, O]{
				Context: ctx,
				Handler: route.Handler,
			}

			// без Prepare дампа примеров нет — TS-типы построит
			// GetDumpWithTypes по reflect-типам I и O
			if route.Prepare != nil {
				route.Prepare(&cll)
			}

			// types из getDocs (там GetWithDefault уже применил дефолты);
			// route.Types читать нельзя: для range-копии замыкание не увидит заполнение
			return cll.GetDumpWithTypes(reg, types.Input, types.Output)
		},
		PrivateAccess:     route.PrivateAccess,
		Description:       route.Description,
		AccessDescription: route.AccessDescription,
		Method:            route.Method,
		Types:             route.Types,
	}
}
