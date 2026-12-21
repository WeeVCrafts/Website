const { withAndroidManifest } = require('expo/config-plugins');

// Keep the Expo notification accent when Firebase supplies its default white.
module.exports = config => withAndroidManifest(config, config => {
  const manifest = config.modResults.manifest;
  const metadata = manifest.application[0]['meta-data'] || [];
  const entry = metadata.find(item =>
    item.$['android:name'] === 'com.google.firebase.messaging.default_notification_color');
  if (entry?.$['android:resource']) {
    manifest.$['xmlns:tools'] = 'http://schemas.android.com/tools';
    entry.$['tools:replace'] = 'android:resource';
  }
  return config;
});
