import { useState } from 'react';
import { StatusBar } from 'expo-status-bar';
import { Pressable, StyleSheet, Text, View } from 'react-native';

const SERVER_URL = 'http://10.0.2.2:8080';
const TIMEOUT_MS = 5000;

type Result =
  | { kind: 'idle' }
  | { kind: 'loading' }
  | { kind: 'ok'; status: string }
  | { kind: 'error'; message: string };

export default function App() {
  const [result, setResult] = useState<Result>({ kind: 'idle' });

  async function ping() {
    setResult({ kind: 'loading' });
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), TIMEOUT_MS);
    try {
      const response = await fetch(`${SERVER_URL}/ping`, { signal: controller.signal });
      if (!response.ok) {
        setResult({ kind: 'error', message: `Le serveur a répondu avec une erreur HTTP ${response.status}.` });
        return;
      }
      const body: unknown = await response.json();
      const status = (body as { status?: unknown } | null)?.status;
      setResult(
        typeof status === 'string'
          ? { kind: 'ok', status }
          : { kind: 'error', message: 'Réponse inattendue du serveur.' },
      );
    } catch {
      setResult({
        kind: 'error',
        message: `Le serveur ne répond pas (${SERVER_URL}). Vérifiez qu'il est lancé.`,
      });
    } finally {
      clearTimeout(timer);
    }
  }

  return (
    <View style={styles.container}>
      <Text style={styles.title} accessibilityRole="header">
        Test de connexion
      </Text>
      <Text>Serveur : {SERVER_URL}</Text>

      <Pressable
        style={styles.button}
        onPress={ping}
        disabled={result.kind === 'loading'}
        accessibilityRole="button"
      >
        <Text style={styles.buttonText}>Tester /ping</Text>
      </Pressable>

      <Text accessibilityLiveRegion="polite" style={result.kind === 'error' ? styles.error : undefined}>
        {result.kind === 'loading' && 'Appel en cours…'}
        {result.kind === 'ok' && `Statut reçu : ${result.status}`}
        {result.kind === 'error' && result.message}
      </Text>

      <StatusBar style="auto" />
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, backgroundColor: '#fff', padding: 24, justifyContent: 'center', gap: 12 },
  title: { fontSize: 24, fontWeight: 'bold' },
  button: {
    backgroundColor: '#1a56db',
    borderRadius: 6,
    padding: 12,
    minHeight: 48,
    justifyContent: 'center',
  },
  buttonText: { color: '#fff', textAlign: 'center', fontWeight: '600' },
  error: { color: '#b91c1c' },
});
