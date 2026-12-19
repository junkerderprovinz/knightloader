package design.halleluja.knightloader.remotewindow

import android.app.Activity
import android.app.DownloadManager
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.res.ColorStateList
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.ColorDrawable
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.URLUtil
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.TextView
import android.window.OnBackInvokedDispatcher
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat

/**
 * The window on another instance of the group: its whole interface in a web
 * view under a bar with the instance's name and a close button. The app
 * serves the view on 127.0.0.1 below the window's path and carries each of
 * its requests to the instance, so the view stays on that path and anything
 * outside it opens in the browser.
 */
class RemoteWindowActivity : Activity() {

  private lateinit var web: WebView
  private val address by lazy { Uri.parse(intent.getStringExtra(EXTRA_URL) ?: "") }

  override fun onCreate(savedInstanceState: Bundle?) {
    super.onCreate(savedInstanceState)
    // What served the page went with the app, so a window Android brings
    // back after ending it has nothing to show.
    if (savedInstanceState != null) {
      finish()
      return
    }
    val background = colour(EXTRA_BACKGROUND, Color.BLACK)
    val surface = colour(EXTRA_SURFACE, background)
    val ink = colour(EXTRA_TEXT, Color.WHITE)
    val accent = colour(EXTRA_ACCENT, ink)
    val light = intent.getBooleanExtra(EXTRA_LIGHT, false)

    WindowCompat.setDecorFitsSystemWindows(window, false)
    window.setBackgroundDrawable(ColorDrawable(background))
    @Suppress("DEPRECATION")
    window.statusBarColor = Color.TRANSPARENT
    @Suppress("DEPRECATION")
    window.navigationBarColor = Color.TRANSPARENT
    WindowInsetsControllerCompat(window, window.decorView).apply {
      isAppearanceLightStatusBars = light
      isAppearanceLightNavigationBars = light
    }

    val title = TextView(this).apply {
      text = intent.getStringExtra(EXTRA_TITLE) ?: ""
      setTextColor(ink)
      setTextSize(TypedValue.COMPLEX_UNIT_SP, TITLE_SP)
      typeface = Typeface.create(Typeface.DEFAULT, Typeface.BOLD)
      maxLines = 1
      ellipsize = TextUtils.TruncateAt.END
      textAlignment = View.TEXT_ALIGNMENT_VIEW_START
    }
    val close = TextView(this).apply {
      text = intent.getStringExtra(EXTRA_CLOSE) ?: ""
      setTextColor(ink)
      setTextSize(TypedValue.COMPLEX_UNIT_SP, BODY_SP)
      gravity = Gravity.CENTER
      minimumHeight = dp(TOUCH_DP)
      minimumWidth = dp(TOUCH_DP)
      setPadding(dp(12), 0, dp(12), 0)
      isClickable = true
      isFocusable = true
      setOnClickListener { finish() }
    }
    val bar = LinearLayout(this).apply {
      orientation = LinearLayout.HORIZONTAL
      gravity = Gravity.CENTER_VERTICAL
      setPadding(dp(16), dp(4), dp(4), dp(4))
      setBackgroundColor(surface)
      addView(title, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
      addView(close)
    }

    val ring = ProgressBar(this).apply {
      isIndeterminate = true
      indeterminateTintList = ColorStateList.valueOf(accent)
    }
    web = WebView(this).apply {
      setBackgroundColor(background)
      // Hidden until its first page is there, as the web interface keeps a
      // window's frame until it loaded.
      visibility = View.INVISIBLE
      settings.javaScriptEnabled = true
      settings.domStorageEnabled = true
      settings.allowFileAccess = false
      settings.allowContentAccess = false
      settings.setGeolocationEnabled(false)
      settings.setSupportMultipleWindows(false)
      webViewClient = object : WebViewClient() {
        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
          if (inside(request.url, address)) return false
          view(request.url)
          return true
        }

        override fun onPageFinished(view: WebView, url: String) {
          view.visibility = View.VISIBLE
          ring.visibility = View.GONE
        }
      }
      setDownloadListener { url, userAgent, disposition, type, _ -> download(url, userAgent, disposition, type) }
    }
    CookieManager.getInstance().setAcceptThirdPartyCookies(web, false)

    val page = FrameLayout(this).apply {
      setBackgroundColor(background)
      addView(web, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))
      addView(ring, FrameLayout.LayoutParams(dp(RING_DP), dp(RING_DP), Gravity.CENTER))
    }
    val column = LinearLayout(this).apply {
      orientation = LinearLayout.VERTICAL
      setBackgroundColor(surface)
      addView(bar, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT))
      addView(page, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f))
    }
    ViewCompat.setOnApplyWindowInsetsListener(column) { view, insets ->
      val bars = insets.getInsets(
        WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout() or WindowInsetsCompat.Type.ime(),
      )
      view.setPadding(bars.left, bars.top, bars.right, bars.bottom)
      insets
    }
    setContentView(column)

    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
      onBackInvokedDispatcher.registerOnBackInvokedCallback(OnBackInvokedDispatcher.PRIORITY_DEFAULT) { back() }
    }
    web.loadUrl(address.toString())
  }

  @Deprecated("Android 13 and later go through the back callback")
  override fun onBackPressed() = back()

  /** Back goes to the window's previous page, and closes the window on its first. */
  private fun back() {
    if (::web.isInitialized && web.canGoBack()) web.goBack() else finish()
  }

  /** A link out of the instance, such as its docs, belongs in the browser. */
  private fun view(uri: Uri) {
    try {
      startActivity(Intent(Intent.ACTION_VIEW, uri).addCategory(Intent.CATEGORY_BROWSABLE))
    } catch (_: ActivityNotFoundException) {
    }
  }

  /** A file the page offers goes to the phone's own downloads. */
  private fun download(url: String, userAgent: String, disposition: String?, type: String?) {
    val uri = Uri.parse(url)
    if (!inside(uri, address)) {
      view(uri)
      return
    }
    val name = URLUtil.guessFileName(url, disposition, type)
    val request = DownloadManager.Request(uri)
      .addRequestHeader("User-Agent", userAgent)
      .setTitle(name)
      .setNotificationVisibility(DownloadManager.Request.VISIBILITY_VISIBLE_NOTIFY_COMPLETED)
    if (type != null) request.setMimeType(type)
    // Below Android 10 the public folder asks for a permission this app does
    // not hold, and the download manager keeps the file in its own.
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
      request.setDestinationInExternalPublicDir(Environment.DIRECTORY_DOWNLOADS, name)
    }
    getSystemService(DownloadManager::class.java)?.enqueue(request)
  }

  override fun onDestroy() {
    if (::web.isInitialized) web.destroy()
    if (isFinishing) {
      onClosed?.invoke()
      onClosed = null
    }
    super.onDestroy()
  }

  private fun colour(extra: String, otherwise: Int): Int =
    runCatching { Color.parseColor(intent.getStringExtra(extra) ?: "") }.getOrDefault(otherwise)

  private fun dp(value: Int): Int = (value * resources.displayMetrics.density).toInt()

  companion object {
    const val EXTRA_URL = "url"
    const val EXTRA_TITLE = "title"
    const val EXTRA_CLOSE = "close"
    const val EXTRA_BACKGROUND = "background"
    const val EXTRA_SURFACE = "surface"
    const val EXTRA_TEXT = "text"
    const val EXTRA_ACCENT = "accent"
    const val EXTRA_LIGHT = "light"

    /** Called once the window that is open is closed. */
    var onClosed: (() -> Unit)? = null

    private const val TITLE_SP = 16f
    private const val BODY_SP = 14f
    private const val TOUCH_DP = 48
    private const val RING_DP = 48

    /** Whether url lies in the window at address: the same place and below its path. */
    fun inside(url: Uri, address: Uri): Boolean =
      url.scheme == address.scheme && url.encodedAuthority == address.encodedAuthority &&
        (url.encodedPath ?: "").startsWith(address.encodedPath ?: "/")
  }
}
