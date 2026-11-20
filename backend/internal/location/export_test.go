package location

// AssertCode は、外部のテストのパッケージ（location_test。verify_integration_test.go）から
// 内部のテストの assertCode を使うための別名。verify_integration_test.go は internal/testutil を使い、
// testutil は internal/server を、server は location を import するので、location のパッケージには置けない。
var AssertCode = assertCode
