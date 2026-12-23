package service

// ProvideScheduledTestServiceWithSettings exposes a single repository to Wire.
// The upstream constructor accepts optional repositories for standalone callers;
// Wire otherwise asks for []SettingRepository instead of the existing binding.
func ProvideScheduledTestServiceWithSettings(
	plans ScheduledTestPlanRepository,
	results ScheduledTestResultRepository,
	templates QualityRuleTemplateRepository,
	accountTests *AccountTestService,
	settings SettingRepository,
) *ScheduledTestService {
	return ProvideScheduledTestService(plans, results, templates, accountTests, settings)
}
