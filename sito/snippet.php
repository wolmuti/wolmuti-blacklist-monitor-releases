/**
 * Wolmuti Blacklist Monitor su wolmuti.com. Si usa con Code Snippets («Esegui ovunque») insieme allo snippet «wolmuti Software».
 *   - https://wolmuti.com/demo/wolmuti-blacklist-monitor/: la demo, cioè la finestra vera del programma con dati inventati,
 *     più le schermate, lo stile e lo script delle cinque pagine del programma;
 *   - nella pagina Tools di ogni lingua mette la scheda del programma, prima di Wolmuti Clone.
 * Sorgente: sito/snippet.php nel repository wolmuti/wolmuti-blacklist-monitor-releases.
 */

if (!defined('ABSPATH')) {
	exit;
}

/* I file arrivano sempre da questo commit del repository: si aggiorna quando si pubblica una versione nuova della pagina o della demo. */
if (!defined('WOLMUTI_BM_COMMIT')) {
	define('WOLMUTI_BM_COMMIT', '@COMMIT@');
}

/* Le cinque pagine del programma, per indirizzo. */
function wolmuti_bm_pagine() {
	return ['it' => 'wolmuti-blacklist-monitor', 'en' => 'wolmuti-blacklist-monitor-en', 'fr' => 'wolmuti-blacklist-monitor-fr', 'pt' => 'wolmuti-blacklist-monitor-pt', 'es' => 'wolmuti-blacklist-monitor-es'];
}

/* Il sito serve i file da qui, con una copia locale. */
add_action('init', function () {
	$radice = '/demo/wolmuti-blacklist-monitor';
	$via = (string) parse_url($_SERVER['REQUEST_URI'] ?? '', PHP_URL_PATH);
	if ($via === $radice) {
		wp_safe_redirect(home_url($radice . '/'));
		exit;
	}
	if (strpos($via, $radice . '/') !== 0) {
		return;
	}
	$file = substr($via, strlen($radice) + 1);
	$file = $file === '' ? 'index.html' : $file;
	$tipi = ['html' => 'text/html; charset=utf-8', 'js' => 'text/javascript; charset=utf-8', 'css' => 'text/css; charset=utf-8', 'svg' => 'image/svg+xml', 'png' => 'image/png', 'jpg' => 'image/jpeg', 'woff2' => 'font/woff2'];
	if (!preg_match('~^(?:(?:fonts|img|schermate|pagina)/)?[A-Za-z0-9_-]+\.(html|js|css|svg|png|jpg|woff2)$~D', $file, $m)) {
		status_header(404);
		exit;
	}
	$da = 'sito/demo/' . $file;
	if (strpos($file, 'schermate/') === 0) {
		$da = 'docs/img/' . substr($file, 10);
	} elseif (strpos($file, 'pagina/') === 0) {
		$da = 'sito/' . substr($file, 7);
	}
	$su = wp_upload_dir();
	$copia = $su['basedir'] . '/wolmuti-blacklist-monitor-demo/' . WOLMUTI_BM_COMMIT . '/' . str_replace('/', '__', $file) . '.bin';
	if (!is_file($copia)) {
		$r = wp_remote_get('https://raw.githubusercontent.com/wolmuti/wolmuti-blacklist-monitor-releases/' . WOLMUTI_BM_COMMIT . '/' . $da, ['timeout' => 20]);
		if (is_wp_error($r) || wp_remote_retrieve_response_code($r) !== 200) {
			status_header(404);
			exit;
		}
		wp_mkdir_p(dirname($copia));
		file_put_contents($copia, wp_remote_retrieve_body($r), LOCK_EX);
	}
	status_header(200);
	header('Content-Type: ' . $tipi[$m[1]]);
	header('X-Content-Type-Options: nosniff');
	header('Cache-Control: public, max-age=' . (in_array($m[1], ['html', 'js', 'css'], true) && empty($_GET['v']) ? 300 : 86400));
	header("Content-Security-Policy: default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'");
	readfile($copia);
	exit;
}, 0);

/* Stile e script, solo nelle cinque pagine del programma. */
add_action('wp_enqueue_scripts', function () {
	if (!is_page(array_values(wolmuti_bm_pagine()))) {
		return;
	}
	$da = home_url('/demo/wolmuti-blacklist-monitor/pagina/');
	$v = substr(WOLMUTI_BM_COMMIT, 0, 10);
	wp_enqueue_style('wolmuti-bm', $da . 'stile.css', [], $v);
	wp_enqueue_script('wolmuti-bm', $da . 'pagina.js', [], $v, true);
});

/* La scheda nelle cinque pagine Tools, solo quando la pagina del programma è pubblicata. Il pulsante usa le parole della scheda che segue. */
add_filter('the_content', function ($html) {
	$l = [51 => 'it', 58 => 'en', 205 => 'fr', 206 => 'pt', 207 => 'es'][get_the_ID()] ?? '';
	if ($l === '' || strpos($html, 'Wolmuti Blacklist Monitor') !== false) {
		return $html;
	}
	$p = get_page_by_path(wolmuti_bm_pagine()[$l]);
	if (!$p || $p->post_status !== 'publish') {
		return $html;
	}
	$t = [
		'it' => ['Posta · Liste spam', 'Controlla ogni giorno se la tua casella è nelle liste spam e prepara le richieste di rimozione.'],
		'en' => ['Mail · Spam lists', 'Checks every day whether your mailbox is on the spam lists and prepares the removal requests.'],
		'fr' => ['E-mail · Listes de spam', 'Contrôle chaque jour si votre boîte mail est dans les listes de spam et prépare les demandes de retrait.'],
		'pt' => ['Correio · Listas de spam', 'Verifica todos os dias se a sua caixa de correio está nas listas de spam e prepara os pedidos de remoção.'],
		'es' => ['Correo · Listas de spam', 'Comprueba cada día si tu buzón está en las listas de spam y prepara las solicitudes de retirada.'],
	][$l];
	return preg_replace_callback('~<div class="wm-pg-card">(?:(?!<div class="wm-pg-card">).)*?<span class="wm-pg-name">Wolmuti Clone</span>.*?<a class="wm-pg-btn"[^>]*>([^<]*)</a></div></div>~s', function ($m) use ($t, $p) {
		return '<div class="wm-pg-card"><button type="button" class="wm-pg-face" aria-expanded="false"><span class="wm-pg-icon"><svg width="44" height="44" viewBox="0 0 24 24" fill="none" stroke="#5BB8FF" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 2l8 3v6c0 5-3.4 9-8 11-4.6-2-8-6-8-11V5zM8 9h8v6H8zM8 9l4 3.5L16 9"/></svg></span><span class="wm-pg-name">Wolmuti Blacklist Monitor</span><span class="wm-pg-tag">'
			. esc_html($t[0]) . '</span></button><div class="wm-pg-more"><span class="wm-pg-name">Wolmuti Blacklist Monitor</span><p>' . esc_html($t[1])
			. '</p><a class="wm-pg-btn" href="' . esc_url(get_permalink($p)) . '">' . $m[1] . '</a></div></div>' . $m[0];
	}, $html, 1) ?? $html;
}, 1002);
