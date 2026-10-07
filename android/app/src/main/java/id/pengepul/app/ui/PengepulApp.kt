package id.pengepul.app.ui

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.compose.*
import id.pengepul.app.R
import id.pengepul.app.core.AppContainer
import id.pengepul.app.core.network.ConnectivityObserver
import id.pengepul.app.ui.designsystem.*

@Composable
fun PengepulApp(container: AppContainer) {
    val model: FoundationViewModel = viewModel(factory = viewModelFactory {
        initializer { FoundationViewModel(container.installationRepository) }
    })
    val state by model.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val connectivity = remember(context) { ConnectivityObserver(context) }
    val offline by connectivity.offline.collectAsStateWithLifecycle(initialValue = false)
    val nav = rememberNavController()
    val entry by nav.currentBackStackEntryAsState()
    val route = entry?.destination?.route
    val items = listOf(
        LameNavigationItem("home", stringResource(R.string.home), LameIcons.home),
        LameNavigationItem("weigh", stringResource(R.string.weigh), LameIcons.weigh),
        LameNavigationItem("history", stringResource(R.string.history), LameIcons.history),
    )
    Scaffold(
        containerColor = LameColors.canvas,
        topBar = { LameTopBar { nav.navigate("about") { launchSingleTop = true } } },
        bottomBar = {
            if (route in items.map { it.route }) {
                LameBottomNavigation(items, route) { destination ->
                    nav.navigate(destination) {
                        popUpTo("home") { saveState = true }
                        launchSingleTop = true
                        restoreState = true
                    }
                }
            }
        },
    ) { insets ->
        Column(Modifier.padding(insets)) {
            LameOfflineIndicator(offline)
            NavHost(nav, startDestination = "login") {
                composable("login") {
                    ShellPage {
                        LameWordmark()
                        ScreenTitle(stringResource(R.string.welcome))
                        Text(stringResource(R.string.product_description), color = LameColors.textSecondary)
                        LameStatusChip(stringResource(R.string.preview))
                        Text(stringResource(R.string.login_placeholder))
                        LameButton(stringResource(R.string.explore), {
                            nav.navigate("home") { popUpTo("login") { inclusive = true } }
                        }, Modifier.fillMaxWidth())
                    }
                }
                composable("home") {
                    ShellPage {
                        ScreenTitle(stringResource(R.string.home))
                        LameStatusChip(stringResource(R.string.preview))
                        LameEmptyState(stringResource(R.string.home_title), stringResource(R.string.home_placeholder), LameIcons.home)
                        Text(stringResource(if (state.initialized) R.string.shell_ready else R.string.shell_loading),
                            style = LameTypography.caption, color = LameColors.textSecondary)
                    }
                }
                composable("weigh") {
                    ShellPage {
                        ScreenTitle(stringResource(R.string.weigh))
                        LameEmptyState(stringResource(R.string.weigh_title), stringResource(R.string.weigh_placeholder), LameIcons.weigh)
                    }
                }
                composable("history") {
                    ShellPage {
                        ScreenTitle(stringResource(R.string.history))
                        LameEmptyState(stringResource(R.string.history_title), stringResource(R.string.history_placeholder), LameIcons.history)
                    }
                }
                composable("about") {
                    ShellPage {
                        LameWordmark()
                        ScreenTitle(stringResource(R.string.about))
                        Text(stringResource(R.string.product_description))
                        LameListRow(stringResource(R.string.brand_origin), stringResource(R.string.brand_meaning))
                        LameListRow(stringResource(R.string.preview), stringResource(R.string.about_placeholder))
                        LameSecondaryButton(stringResource(R.string.back), { nav.popBackStack() })
                    }
                }
            }
        }
    }
}

@Composable
private fun ShellPage(content: @Composable ColumnScope.() -> Unit) {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.TopCenter) {
        Column(Modifier.widthIn(max = LameSize.content).fillMaxWidth().verticalScroll(rememberScrollState())
            .padding(LameSpacing.large), verticalArrangement = Arrangement.spacedBy(LameSpacing.large), content = content)
    }
}

@Composable
private fun ScreenTitle(title: String) {
    Text(title, Modifier.semantics { heading() }, style = LameTypography.titleLarge)
}