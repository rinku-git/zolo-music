package com.zolo.music.ui

import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.LibraryMusic
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.navigation.NavGraph.Companion.findStartDestination
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import com.zolo.music.R
import com.zolo.music.data.SessionState
import com.zolo.music.data.SessionUser
import com.zolo.music.ui.theme.ZoloGold
import com.zolo.music.ui.theme.ZoloMuted
import com.zolo.music.ui.theme.ZoloTheme
import com.zolo.music.ui.viewmodel.AuthViewModel
import com.zolo.music.ui.viewmodel.PlayerViewModel

private val TopLevelRoutes = setOf("home", "search", "library", "settings")

@Composable
fun ZoloRoot(authViewModel: AuthViewModel = hiltViewModel()) {
    val state by authViewModel.state.collectAsStateWithLifecycle()

    ZoloTheme {
        Surface(
            modifier = Modifier.fillMaxSize(),
            color = MaterialTheme.colorScheme.background,
        ) {
            when (val current = state) {
                SessionState.Loading -> SplashScreen()
                SessionState.LoggedOut -> LoginScreen()
                is SessionState.LoggedIn -> MainNavigation(
                    user = current.user,
                    onLogout = authViewModel::logout,
                )
            }
        }
    }
}

@Composable
private fun SplashScreen() {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            Image(
                painter = painterResource(R.drawable.zolo_logo),
                contentDescription = "Zolo",
                modifier = Modifier.height(72.dp),
                contentScale = ContentScale.Fit,
            )
            Spacer(Modifier.height(24.dp))
            CircularProgressIndicator(color = MaterialTheme.colorScheme.primary)
        }
    }
}

@Composable
private fun MainNavigation(
    user: SessionUser,
    onLogout: () -> Unit,
    playerViewModel: PlayerViewModel = hiltViewModel(),
) {
    val navController = rememberNavController()
    val backStackEntry by navController.currentBackStackEntryAsState()
    val route = backStackEntry?.destination?.route

    // La pestaña resaltada es la de origen mientras se navega dentro de un detalle.
    var activeTab by rememberSaveable { mutableStateOf("home") }
    if (route != null && route in TopLevelRoutes) activeTab = route

    // Reproductor y cola viven como overlays sobre el NavHost: la pantalla de
    // origen y el chrome (mini player + barra) quedan ya colocados detrás, así
    // al minimizar el reproductor se revela la pantalla sin saltos ni parpadeo.
    var playerOpen by rememberSaveable { mutableStateOf(false) }
    var queueOpen by rememberSaveable { mutableStateOf(false) }

    BackHandler(enabled = queueOpen) { queueOpen = false }
    BackHandler(enabled = !queueOpen && playerOpen) { playerOpen = false }

    Box(Modifier.fillMaxSize()) {
        Column(Modifier.fillMaxSize()) {
            NavHost(
                navController = navController,
                startDestination = "home",
                modifier = Modifier.weight(1f),
                enterTransition = { fadeIn(animationSpec = tween(200)) },
                exitTransition = { fadeOut(animationSpec = tween(200)) },
                popEnterTransition = { fadeIn(animationSpec = tween(200)) },
                popExitTransition = { fadeOut(animationSpec = tween(200)) },
            ) {
                composable("home") {
                    HomeScreen(
                        user = user,
                        onLogout = onLogout,
                        onReleaseClick = { navController.navigate("release/$it") },
                    )
                }
                composable("search") {
                    SearchScreen(
                        onArtistClick = { navController.navigate("artist/$it") },
                        onReleaseClick = { navController.navigate("release/$it") },
                        onCollectionClick = { kind, id -> navController.navigate("collection/$kind/$id") },
                    )
                }
                composable("collection/{kind}/{id}") {
                    CollectionScreen(onBack = { navController.popBackStack() })
                }
                composable("library") {
                    LibraryScreen(
                        onArtistClick = { navController.navigate("artist/$it") },
                        onReleaseClick = { navController.navigate("release/$it") },
                        onPlaylistClick = { navController.navigate("playlist/$it") },
                        onFavoritesClick = { navController.navigate("library/favorites") },
                        onDownloadsClick = { navController.navigate("library/downloads") },
                    )
                }
                composable("library/favorites") {
                    FavoritesScreen(onBack = { navController.popBackStack() })
                }
                composable("library/downloads") {
                    DownloadsScreen(onBack = { navController.popBackStack() })
                }
                composable("settings") {
                    SettingsScreen(
                        user = user,
                        onLogout = onLogout,
                        onDownloadsClick = { navController.navigate("library/downloads") },
                        onPrivacyClick = { navController.navigate("settings/privacy") },
                    )
                }
                composable("settings/privacy") {
                    PrivacyScreen(onBack = { navController.popBackStack() })
                }
                composable("artist/{artistId}") {
                    ArtistScreen(
                        onBack = { navController.popBackStack() },
                        onReleaseClick = { navController.navigate("release/$it") },
                    )
                }
                composable("release/{releaseId}") {
                    ReleaseScreen(
                        onBack = { navController.popBackStack() },
                        onArtistClick = { navController.navigate("artist/$it") },
                    )
                }
                composable("playlist/{playlistId}") {
                    PlaylistScreen(onBack = { navController.popBackStack() })
                }
            }

            MiniPlayerHost(
                playerViewModel = playerViewModel,
                onOpen = { playerOpen = true },
            )

            ZoloBottomBar(
                currentRoute = activeTab,
                onNavigate = { target ->
                    // Cada pestaña se abre siempre en su raíz: se descarta el
                    // detalle abierto y no se restaura una pantalla profunda.
                    navController.navigate(target) {
                        popUpTo(navController.graph.findStartDestination().id) {
                            inclusive = false
                            saveState = false
                        }
                        launchSingleTop = true
                        restoreState = false
                    }
                },
            )
        }

        AnimatedVisibility(
            visible = playerOpen,
            modifier = Modifier.fillMaxSize(),
            enter = slideInVertically(initialOffsetY = { it }, animationSpec = tween(300)) +
                fadeIn(animationSpec = tween(180)),
            exit = slideOutVertically(targetOffsetY = { it }, animationSpec = tween(280)) +
                fadeOut(animationSpec = tween(200)),
        ) {
            PlayerScreen(
                onBack = { playerOpen = false },
                onOpenQueue = { queueOpen = true },
                viewModel = playerViewModel,
            )
        }

        AnimatedVisibility(
            visible = queueOpen,
            modifier = Modifier.fillMaxSize(),
            enter = slideInHorizontally(initialOffsetX = { it }, animationSpec = tween(260)) +
                fadeIn(animationSpec = tween(180)),
            exit = slideOutHorizontally(targetOffsetX = { it }, animationSpec = tween(240)) +
                fadeOut(animationSpec = tween(160)),
        ) {
            QueueScreen(
                onBack = { queueOpen = false },
                viewModel = playerViewModel,
            )
        }
    }
}

@Composable
private fun MiniPlayerHost(playerViewModel: PlayerViewModel, onOpen: () -> Unit) {
    val playback by playerViewModel.state.collectAsStateWithLifecycle()
    if (playback.title != null) {
        MiniPlayer(
            state = playback,
            onOpen = onOpen,
            onToggle = playerViewModel::toggle,
            onNext = playerViewModel::next,
        )
    }
}

private data class BottomTab(
    val route: String,
    val label: String,
    val icon: ImageVector,
)

@Composable
private fun ZoloBottomBar(currentRoute: String, onNavigate: (String) -> Unit) {
    val tabs = listOf(
        BottomTab("home", "Inicio", Icons.Filled.Home),
        BottomTab("search", "Buscar", Icons.Filled.Search),
        BottomTab("library", "Biblioteca", Icons.Filled.LibraryMusic),
        BottomTab("settings", "Ajustes", Icons.Filled.Settings),
    )
    NavigationBar(
        containerColor = Color(0xFF0C0C0C),
        tonalElevation = 0.dp,
    ) {
        tabs.forEach { tab ->
            val selected = currentRoute == tab.route
            NavigationBarItem(
                selected = selected,
                onClick = { onNavigate(tab.route) },
                icon = { Icon(tab.icon, contentDescription = tab.label) },
                label = { Text(tab.label, fontSize = 11.sp) },
                colors = NavigationBarItemDefaults.colors(
                    selectedIconColor = Color.Black,
                    selectedTextColor = ZoloGold,
                    indicatorColor = ZoloGold,
                    unselectedIconColor = ZoloMuted.copy(alpha = 0.8f),
                    unselectedTextColor = ZoloMuted.copy(alpha = 0.8f),
                ),
            )
        }
    }
}
