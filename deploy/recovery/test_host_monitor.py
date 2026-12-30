import importlib.util
import pathlib
import unittest


MODULE_PATH = pathlib.Path(__file__).with_name("host_monitor.py")
SPEC = importlib.util.spec_from_file_location("host_monitor", MODULE_PATH)
host_monitor = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(host_monitor)


class HostMonitorNotificationTests(unittest.TestCase):
    def test_resource_alert_requires_four_probes(self):
        state = {}
        self.assertIsNone(host_monitor.transition(state, "resource", True, 4, now=100))
        self.assertIsNone(host_monitor.transition(state, "resource", True, 4, now=200))
        self.assertIsNone(host_monitor.transition(state, "resource", True, 4, now=300))
        self.assertEqual(
            host_monitor.transition(state, "resource", True, 4, now=400),
            "resource_pressure",
        )
        self.assertTrue(state["resource"]["alerted"])

    def test_short_incident_recovery_is_suppressed(self):
        state = {}
        host_monitor.transition(state, "resource", True, 1, now=100)
        host_monitor.transition(state, "resource", False, 1, now=500)
        self.assertFalse(
            host_monitor.should_notify(
                state["resource"], "resource_recovered", 500, 1800, 900
            )
        )

    def test_long_incident_recovery_is_notified(self):
        state = {}
        host_monitor.transition(state, "resource", True, 1, now=100)
        host_monitor.transition(state, "resource", False, 1, now=1100)
        self.assertTrue(
            host_monitor.should_notify(
                state["resource"], "resource_recovered", 1100, 1800, 900
            )
        )

    def test_alert_cooldown_suppresses_flapping_notification(self):
        item = {}
        self.assertTrue(host_monitor.should_notify(item, "resource_pressure", 1000, 1800, 900))
        self.assertFalse(host_monitor.should_notify(item, "resource_pressure", 2000, 1800, 900))
        self.assertTrue(host_monitor.should_notify(item, "resource_pressure", 3000, 1800, 900))


if __name__ == "__main__":
    unittest.main()
