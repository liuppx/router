package model

import (
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
)

func TestPostgresConcurrentPackageRenewals(t *testing.T) {
	a, b := postgresTestPools(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(a.AutoMigrate(&User{}, &GroupCatalog{}, &GroupModel{}, &ServicePackage{}, &ServicePackageVisibleUser{},
		&UserPackageSubscription{}, &TopupOrder{}, &UserNotificationEvent{}, &NodePackageGrant{}))
	user, group, pkg := strings.Repeat("a", 32), strings.Repeat("b", 32), strings.Repeat("c", 32)
	check(a.Create(&User{Id: user, Username: "buyer", Status: UserStatusEnabled}).Error)
	check(a.Create(&GroupCatalog{Id: group, Name: "test", Enabled: true}).Error)
	check(a.Create(&ServicePackage{Id: pkg, Name: "monthly", GroupID: group, PackageType: ServicePackageTypeRequestQuota,
		QuotaMetric: ServicePackageQuotaMetricRequestCount, PeriodLimit: 100, DurationDays: 30, Enabled: true}).Error)
	now := time.Now().Unix()
	before := now + 86400
	sub := UserPackageSubscription{Id: strings.Repeat("d", 32), UserID: user, PackageID: pkg, GroupID: group,
		PackageType: ServicePackageTypeRequestQuota, QuotaMetric: ServicePackageQuotaMetricRequestCount,
		StartedAt: now - 86400, ExpiresAt: before, Status: UserPackageSubscriptionStatusActive}
	check(a.Create(&sub).Error)
	order := func(id string) TopupOrder {
		o := TopupOrder{Id: id, UserID: user, Status: TopupOrderStatusPaid, ProviderName: nodePaymentProviderName,
			Source: TopupOrderSourceTopUpAPI, NodeMerchantID: "merchant", ProviderOrderID: id, TransactionID: id,
			BusinessType: TopupOrderBusinessPackage, OperationType: TopupOrderOperationRenew, PackageID: pkg,
			GroupID: group, Amount: 1, Currency: "CNY", PaidAt: now}
		check(a.Create(&o).Error)
		return o
	}
	// Hold both transactions after their initial, unlocked subscription lookup.
	ready := make(chan struct{}, 2)
	release := make(chan struct{})
	done := make(chan error, 2)
	for i, db := range []*gorm.DB{a, b} {
		o := order(strings.Repeat(string(rune('1'+i)), 32))
		var first sync.Once
		check(db.Callback().Query().After("gorm:query").Register("renewal:both_read", func(tx *gorm.DB) {
			if tx.Statement.Table == UserPackageSubscriptionsTableName && tx.RowsAffected == 1 {
				first.Do(func() { ready <- struct{}{}; <-release })
			}
		}))
		go func() {
			_, _, err := FulfillTopupOrderWithDB(db, o.Id)
			done <- err
		}()
	}
	for range 2 {
		select {
		case <-ready:
		case <-time.After(5 * time.Second):
			close(release)
			t.Fatalf("initial reads did not overlap: %v, %v", <-done, <-done)
		}
	}
	close(release)
	first, second := <-done, <-done
	check(first)
	check(second)
	var count int64
	check(a.Model(&TopupOrder{}).Where("status = ?", TopupOrderStatusFulfilled).Count(&count).Error)
	check(a.First(&sub).Error)
	if count != 2 || sub.ExpiresAt != before+60*86400 {
		t.Fatalf("fulfilled=%d extended=%d days", count, (sub.ExpiresAt-before)/86400)
	}
	var grants []NodePackageGrant
	check(a.Order("expires_at").Find(&grants).Error)
	if len(grants) != 2 || grants[0].PreviousExpiresAt != before || grants[1].PreviousExpiresAt != grants[0].ExpiresAt || grants[1].ExpiresAt != sub.ExpiresAt {
		t.Fatalf("inconsistent grant history: %+v", grants)
	}
	// Suppress the UPDATE to verify that a zero-row write cannot fulfill the order.
	check(a.Exec("CREATE FUNCTION skip_renewal() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$").Error)
	check(a.Exec("CREATE TRIGGER skip_renewal BEFORE UPDATE ON user_package_subscriptions FOR EACH ROW EXECUTE FUNCTION skip_renewal()").Error)
	o := order(strings.Repeat("3", 32))
	if _, _, err := FulfillTopupOrderWithDB(a, o.Id); err == nil {
		t.Fatal("expected a zero-row update to fail")
	}
	check(a.First(&o).Error)
	if o.Status != TopupOrderStatusPaid {
		t.Fatalf("unapplied renewal status=%s", o.Status)
	}
}
