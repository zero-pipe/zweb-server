package onvif

import "testing"

func TestMapTopicType(t *testing.T) {
	cases := []struct{ topic, want string }{
		{"tns1:RuleEngine/CellMotionDetector/Motion", "motion"},
		{"tns1:VideoSource/MotionAlarm", "motion"},
		{"tns1:RuleEngine/LineDetector/Crossed", "line_crossing"},
		{"tns1:RuleEngine/FieldDetector/ObjectsInside", "intrusion"},
		{"tns1:RuleEngine/MyRuleDetector/PeopleDetect", ""},
		{"tns1:VideoSource/GlobalSceneChange/Tamper", "tamper"},
		{"tns1:VideoSource/VideoLoss", "video_loss"},
		{"tns1:AudioAnalytics/Audio/DetectedSound", "audio_abnormal"},
		{"tns1:Monitoring/ProcessorUsage", ""},
		{"tns1:Device/HardwareFailure/StorageFailure", ""},
	}
	for _, c := range cases {
		if got := mapTopicType(c.topic); got != c.want {
			t.Errorf("mapTopicType(%q) = %q, want %q", c.topic, got, c.want)
		}
	}
}

func TestIsActiveState(t *testing.T) {
	cases := []struct {
		data map[string]string
		want bool
	}{
		{map[string]string{"IsMotion": "true"}, true},
		{map[string]string{"IsMotion": "false"}, false},
		{map[string]string{"State": "true"}, true},
		{map[string]string{"State": "false"}, false},
		{map[string]string{"LogicalState": "active"}, true},
		{map[string]string{"Failed": "true"}, true},
		{map[string]string{"Value": "20"}, false},
		{nil, false},
	}
	for _, c := range cases {
		if got := isActiveState(c.data); got != c.want {
			t.Errorf("isActiveState(%v) = %v, want %v", c.data, got, c.want)
		}
	}
}

func TestBuildCapabilities(t *testing.T) {
	noPTZ := buildCapabilities(&Profile{})
	if len(noPTZ) != 2 || noPTZ[0].Operation != "play" || noPTZ[1].Operation != "event" {
		t.Errorf("unexpected caps without PTZ: %+v", noPTZ)
	}
	withPTZ := buildCapabilities(&Profile{HasPTZ: true})
	if len(withPTZ) != 4 {
		t.Errorf("expected 4 caps with PTZ, got %d", len(withPTZ))
	}
	for _, c := range withPTZ {
		if !c.Usable() {
			t.Errorf("capability %s should be usable", c.Operation)
		}
	}
}
