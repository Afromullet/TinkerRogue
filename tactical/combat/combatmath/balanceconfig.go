package combatmath

import (
	"errors"
	"log"

	"game_main/templates"
)

// CombatBalanceConfig holds combat balance tuning values, loaded from JSON.
type CombatBalanceConfig struct {
	Counterattack CounterattackBalance `json:"counterattack"`
	Critical      CriticalBalance      `json:"critical"`
}

type CounterattackBalance struct {
	DamageMultiplier float64 `json:"damageMultiplier"` // Fraction of normal damage on counterattack (e.g. 0.5 = 50%)
	HitPenalty       int     `json:"hitPenalty"`       // Hit chance penalty on counterattack (e.g. 20 = -20%)
}

type CriticalBalance struct {
	DamageMultiplier float64 `json:"damageMultiplier"` // Damage multiplier on critical hit (e.g. 1.5 = 150%)
}

// CombatBalance is the global combat balance config, loaded at startup.
var CombatBalance CombatBalanceConfig

var combatBalanceLoader = templates.Loader[CombatBalanceConfig]{
	Name:     "combatbalance",
	Path:     templates.CombatBalanceConfigPath,
	Validate: validateCombatBalance,
}

// LoadCombatBalanceConfig reads combat balance tuning values from JSON. A
// missing, unparseable or out-of-range file is an error: with zero values a
// counterattack deals no damage and a critical hit deals none either.
func LoadCombatBalanceConfig() error {
	cfg, err := combatBalanceLoader.Load()
	if err != nil {
		return err
	}
	CombatBalance = cfg
	log.Printf("[combatmath] combat balance loaded")
	return nil
}

func validateCombatBalance(cfg *CombatBalanceConfig) error {
	var errs []error
	if cfg.Counterattack.DamageMultiplier <= 0 || cfg.Counterattack.DamageMultiplier > 1.0 {
		errs = append(errs, errors.New("counterattack.damageMultiplier must be greater than 0 and at most 1"))
	}
	if cfg.Counterattack.HitPenalty < 0 {
		errs = append(errs, errors.New("counterattack.hitPenalty must not be negative"))
	}
	if cfg.Critical.DamageMultiplier < 1.0 {
		errs = append(errs, errors.New("critical.damageMultiplier must be at least 1"))
	}
	return errors.Join(errs...)
}
