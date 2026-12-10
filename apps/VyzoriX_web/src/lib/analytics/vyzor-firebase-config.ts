export interface VyzorFirebaseConfig {
  apiKey: string;
  authDomain: string;
  projectId: string;
  storageBucket: string;
  messagingSenderId: string;
  appId: string;
  measurementId: string;
}

function env(key: string): string {
  return ((import.meta.env[key] as string | undefined) ?? '').trim();
}

export function readVyzorFirebaseConfig(): VyzorFirebaseConfig | null {
  const config: VyzorFirebaseConfig = {
    apiKey: env('VITE_FIREBASE_API_KEY'),
    authDomain: env('VITE_FIREBASE_AUTH_DOMAIN'),
    projectId: env('VITE_FIREBASE_PROJECT_ID'),
    storageBucket: env('VITE_FIREBASE_STORAGE_BUCKET'),
    messagingSenderId: env('VITE_FIREBASE_MESSAGING_SENDER_ID'),
    appId: env('VITE_FIREBASE_APP_ID'),
    measurementId: env('VITE_FIREBASE_MEASUREMENT_ID'),
  };

  if (!config.apiKey || !config.projectId || !config.appId || !config.measurementId) {
    return null;
  }

  return config;
}
