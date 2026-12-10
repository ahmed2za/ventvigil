package io.github.ahmed2za.ventvigil

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import io.github.ahmed2za.ventvigil.ui.MainScreen
import io.github.ahmed2za.ventvigil.ui.MainViewModel
import io.github.ahmed2za.ventvigil.ui.VentVigilTheme
import kotlinx.coroutines.launch

class MainActivity : ComponentActivity() {
    private val viewModel: MainViewModel by viewModels {
        viewModelFactory {
            initializer { MainViewModel((application as VentVigilApp).container.repository) }
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // The app is drawn on paper, so system icons stay dark in dark mode too.
        val transparent = android.graphics.Color.TRANSPARENT
        enableEdgeToEdge(
            SystemBarStyle.light(transparent, transparent),
            SystemBarStyle.light(transparent, transparent),
        )
        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) { viewModel.stayConnected() }
        }
        setContent {
            VentVigilTheme { MainScreen(viewModel) }
        }
    }
}
